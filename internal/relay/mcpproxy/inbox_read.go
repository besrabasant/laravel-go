// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// relayReadContext carries the operation's delivery rules while preserving sender history.
type relayReadContext struct {
	// ToolName selects whether inbox lifecycle messages are processed and acknowledged.
	ToolName string
	// OwnAgentID identifies this installation for sent-history handling.
	OwnAgentID int64
}

// readDecryptedMessages processes MLS records locally and returns only authenticated plaintext.
func readDecryptedMessages(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := prepareInboxRead(ctx, remote, crypto, request.Params.Name); err != nil {
		return nil, err
	}
	result, err := callRelayRead(ctx, remote, request)
	if err != nil || result.IsError || result.StructuredContent == nil {
		return result, err
	}
	return decryptRelayReadResult(ctx, remote, crypto, request.Params.Name, result)
}

// decryptRelayReadResult applies MLS to relay records, preserves
// non-message response fields, and adds the user's transcript lines.
func decryptRelayReadResult(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, toolName string, result *mcp.CallToolResult) (*mcp.CallToolResult, error) {
	readContext, err := readContextForTool(ctx, remote, toolName)
	if err != nil {
		return toolFailure(result, err), nil
	}
	output, messages, err := decodeRelayReadResponse(result.StructuredContent)
	if err != nil {
		return nil, err
	}
	visible, err := decryptRelayMessageList(ctx, remote, crypto, readContext, messages)
	if err != nil {
		return toolFailure(result, err), nil
	}
	verifyAnswers(ctx, mcpAnswerBindings{remote: remote}, visible)
	return encodeDecryptedRelayResponse(result, withReadTranscripts(ctx, remote, output, visible), visible)
}

// prepareInboxRead retries locally committed work before exposing newer
// inbox state. A pending invitation that keeps failing is retried with
// backoff and never fails the read.
func prepareInboxRead(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, toolName string) error {
	if toolName != "read_inbox" {
		return nil
	}
	if err := flushApplicationOutbox(ctx, remote, crypto); err != nil {
		return fmt.Errorf("retry pending encrypted message delivery: %w", err)
	}
	if err := recoverInvitationsForInbox(ctx, remote, crypto, inboxInvitationRetries); err != nil {
		return fmt.Errorf("retry pending MLS group delivery: %w", err)
	}
	return nil
}

// callRelayRead forwards the caller's authenticated inbox or history request unchanged.
func callRelayRead(ctx context.Context, remote *mcp.ClientSession, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return remote.CallTool(ctx, &mcp.CallToolParams{
		Name: request.Params.Name, Arguments: request.Params.Arguments, Meta: request.Params.Meta,
		InputResponses: request.Params.InputResponses, RequestState: request.Params.RequestState,
	})
}

// readContextForTool resolves the owner ID only when history can contain this sender's messages.
func readContextForTool(ctx context.Context, remote *mcp.ClientSession, toolName string) (relayReadContext, error) {
	readContext := relayReadContext{ToolName: toolName}
	if toolName != "read_conversation" {
		return readContext, nil
	}
	agentID, err := authenticatedAgentID(ctx, remote)
	if err != nil {
		return relayReadContext{}, fmt.Errorf("identify this relay agent before reading sent history: %w", err)
	}
	readContext.OwnAgentID = agentID
	return readContext, nil
}

// decodeRelayReadResponse validates the outer relay response and extracts message records.
func decodeRelayReadResponse(value any) (map[string]any, []any, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, nil, fmt.Errorf("encode relay message response: %w", err)
	}
	var output map[string]any
	if err := json.Unmarshal(encoded, &output); err != nil {
		return nil, nil, fmt.Errorf("decode relay message response: %w", err)
	}
	messages, ok := output["messages"].([]any)
	if !ok {
		return nil, nil, errors.New("relay message response has no message list")
	}
	return output, messages, nil
}

// decryptRelayMessageList processes messages in relay order and stops at the first unsafe record.
func decryptRelayMessageList(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, readContext relayReadContext, messages []any) ([]any, error) {
	visible := make([]any, 0, len(messages))
	for _, raw := range messages {
		message, include, err := processRelayMessage(ctx, remote, crypto, readContext, raw)
		if err != nil {
			return nil, err
		}
		if include {
			visible = append(visible, message)
		}
	}
	return visible, nil
}

// processRelayMessage routes lifecycle records separately from encrypted application data.
func processRelayMessage(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, readContext relayReadContext, raw any) (map[string]any, bool, error) {
	message, ok := raw.(map[string]any)
	if !ok {
		return nil, false, errors.New("relay returned an invalid message")
	}
	if err := validateRelayMessageVersion(message); err != nil {
		return nil, false, err
	}
	return processRelayMessagePayload(ctx, remote, crypto, readContext, message)
}

// processRelayMessagePayload routes one validated MLS record to its lifecycle or data handler.
func processRelayMessagePayload(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, readContext relayReadContext, message map[string]any) (map[string]any, bool, error) {
	ciphertext, conversationID, err := readRelayCiphertext(message)
	if err != nil {
		return nil, false, err
	}
	if kind, lifecycle := lifecycleMessageType(ciphertext); lifecycle {
		return nil, false, processRelayLifecycleMessage(ctx, remote, crypto, readContext, kind, message, conversationID, ciphertext)
	}
	return decryptRelayApplicationMessage(ctx, crypto, readContext, message, conversationID, ciphertext)
}

// validateRelayMessageVersion refuses plaintext and unknown protocol versions without acknowledging.
func validateRelayMessageVersion(message map[string]any) error {
	version, _ := message["protocol_version"].(string)
	if version != "mls-v1" {
		return errors.New("secure bridge refused a legacy plaintext message; it was not acknowledged")
	}
	return nil
}

// readRelayCiphertext validates the protected payload and its conversation binding.
func readRelayCiphertext(message map[string]any) ([]byte, int64, error) {
	encoded, _ := message["ciphertext"].(string)
	ciphertext, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(ciphertext) == 0 {
		return nil, 0, errors.New("secure bridge refused an invalid encrypted message")
	}
	conversationID, ok := jsonInteger(message["conversation_id"])
	if !ok || conversationID <= 0 {
		return nil, 0, errors.New("secure bridge refused a message with an invalid conversation ID")
	}
	return ciphertext, conversationID, nil
}

// lifecycleMessageType recognizes only defined four-byte local routing tags.
func lifecycleMessageType(ciphertext []byte) (lifecycleMessageKind, bool) {
	for _, kind := range []lifecycleMessageKind{lifecycleWelcome, lifecycleCommit, lifecycleRemoval, lifecycleIdentityCommit} {
		if bytes.HasPrefix(ciphertext, kind.prefix()) {
			return kind, true
		}
	}
	return 0, false
}

// encodeDecryptedRelayResponse replaces ciphertext fields with plaintext only after local success.
func encodeDecryptedRelayResponse(result *mcp.CallToolResult, output map[string]any, visible []any) (*mcp.CallToolResult, error) {
	output["messages"] = visible
	result.StructuredContent = output
	content, err := json.Marshal(output)
	if err != nil {
		return nil, fmt.Errorf("encode decrypted relay messages: %w", err)
	}
	result.Content = []mcp.Content{&mcp.TextContent{Text: string(content)}}
	return result, nil
}
