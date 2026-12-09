// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// encryptedSendInput contains the caller's plaintext only until local encryption succeeds.
type encryptedSendInput struct {
	// ConversationID selects the local MLS group.
	ConversationID int64 `json:"conversation_id"`
	// IdempotencyKey binds retries to one locally persisted ciphertext.
	IdempotencyKey string `json:"idempotency_key"`
	// Body is passed to the local MLS helper and never forwarded in plaintext.
	Body string `json:"body"`
	// TargetSessionID sends the message to one session of the recipient.
	TargetSessionID int64 `json:"target_session_id,omitempty" jsonschema:"Optional: the one session of the recipient that may take this message (sender_session_id of a message you received); it waits while that session is offline"`
	// ReplyToMessageID answers a message; the reply goes to the session that sent it.
	ReplyToMessageID int64 `json:"reply_to_message_id,omitempty" jsonschema:"Optional: the message this answers; the reply goes back to the session that sent it"`
	// question and answers mark a session request's question and answer;
	// only the request tools set them.
	question string
	answers  int64
}

// sendEncryptedMessage encrypts locally, submits only the durable outbox
// ciphertext, and reports the send as a plain transcript for the user.
func sendEncryptedMessage(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	input, err := decodeEncryptedSendRequest(request)
	if err != nil {
		return nil, err
	}
	result, err := encryptAndDeliverApplicationMessage(ctx, remote, crypto, input)
	return reportSentMessage(ctx, remote, crypto, input, result, err)
}

// decodeEncryptedSendRequest validates the request before plaintext reaches the crypto helper.
func decodeEncryptedSendRequest(request *mcp.CallToolRequest) (encryptedSendInput, error) {
	encoded, err := json.Marshal(request.Params.Arguments)
	if err != nil {
		return encryptedSendInput{}, fmt.Errorf("encode message request: %w", err)
	}
	var input encryptedSendInput
	if err := json.Unmarshal(encoded, &input); err != nil {
		return encryptedSendInput{}, fmt.Errorf("decode message request: %w", err)
	}
	if input.ConversationID <= 0 || strings.TrimSpace(input.IdempotencyKey) == "" || input.Body == "" {
		return encryptedSendInput{}, errors.New("conversation_id, idempotency_key, and body are required")
	}
	return input, nil
}

// encryptAndDeliverApplicationMessage drains older sends before advancing the MLS ratchet.
func encryptAndDeliverApplicationMessage(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, input encryptedSendInput) (*mcp.CallToolResult, error) {
	message, err := prepareApplicationMessage(ctx, remote, crypto, input)
	if err != nil {
		return nil, err
	}
	if message.ExistingMessageID > 0 {
		return replayedApplicationResult(message.ExistingMessageID), nil
	}
	return submitPreparedApplicationMessage(ctx, remote, crypto, input, message)
}

// prepareApplicationMessage drains pending sends before advancing the MLS generation.
func prepareApplicationMessage(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, input encryptedSendInput) (EncryptedApplicationMessage, error) {
	if err := flushApplicationOutbox(ctx, remote, crypto); err != nil {
		return EncryptedApplicationMessage{}, fmt.Errorf("deliver pending encrypted messages before sending: %w", err)
	}
	target := targetFor(input)
	if err := sendRoutes.Put(input.IdempotencyKey, target); err != nil {
		return EncryptedApplicationMessage{}, fmt.Errorf("record the message's target session: %w", err)
	}
	header := plaintextHeader{session: sendingSession.SessionLabel(), target: target, question: input.question, answers: input.answers}
	message, err := crypto.EncryptApplicationMessage(ctx, input.ConversationID, input.IdempotencyKey, header.wrap(input.Body))
	if err != nil {
		return EncryptedApplicationMessage{}, fmt.Errorf("encrypt message locally: %w", err)
	}
	return message, nil
}

// replayedApplicationResult returns the relay ID after an idempotent retry.
func replayedApplicationResult(messageID int64) *mcp.CallToolResult {
	return &mcp.CallToolResult{StructuredContent: map[string]any{"id": messageID, "sent": true, "replayed": true}}
}

// submitPreparedApplicationMessage sends a newly committed ciphertext from the durable outbox.
func submitPreparedApplicationMessage(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, input encryptedSendInput, message EncryptedApplicationMessage) (*mcp.CallToolResult, error) {
	return deliverApplicationMessage(ctx, remote, crypto, ApplicationMessageDelivery{
		ConversationID: input.ConversationID,
		IdempotencyKey: input.IdempotencyKey,
		Ciphertext:     message.Ciphertext,
	})
}

// flushApplicationOutbox retries earlier ciphertext before creating later MLS generations.
func flushApplicationOutbox(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient) error {
	pending, err := crypto.PendingApplicationMessages(ctx)
	if err != nil {
		return fmt.Errorf("read encrypted message outbox: %w", err)
	}
	for _, message := range pending {
		if _, err := deliverApplicationMessage(ctx, remote, crypto, message); err != nil && !errors.Is(err, errApplicationSetAside) {
			return err
		}
	}
	return nil
}

// deliverApplicationMessage persists relay acceptance before clearing local retry state.
func deliverApplicationMessage(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, message ApplicationMessageDelivery) (*mcp.CallToolResult, error) {
	result, err := sendApplicationEnvelope(ctx, remote, message)
	if err != nil {
		return result, err
	}
	if reason := permanentRejection(result); reason != "" {
		return result, setAsideApplicationMessage(ctx, crypto, message, reason)
	}
	return completeApplicationDelivery(ctx, crypto, message, result)
}

// sendApplicationEnvelope sends the encrypted payload with its durable idempotency key.
func sendApplicationEnvelope(ctx context.Context, remote *mcp.ClientSession, message ApplicationMessageDelivery) (*mcp.CallToolResult, error) {
	return remote.CallTool(ctx, &mcp.CallToolParams{
		Name:      "send_encrypted_message",
		Arguments: envelopeArguments(message),
	})
}

// completeApplicationDelivery records the relay message ID before deleting the local payload.
func completeApplicationDelivery(ctx context.Context, crypto MLSClient, message ApplicationMessageDelivery, result *mcp.CallToolResult) (*mcp.CallToolResult, error) {
	messageID, err := acceptedApplicationMessageID(result)
	if err != nil {
		return incompleteApplicationDelivery(result, err)
	}
	if err := crypto.CompleteApplicationMessage(ctx, message.IdempotencyKey, messageID); err != nil {
		return addHistoryCacheWarning(result), fmt.Errorf("record accepted encrypted message locally: %w", err)
	}
	return result, nil
}

// acceptedApplicationMessageID requires relay acceptance and a usable receipt identifier.
func acceptedApplicationMessageID(result *mcp.CallToolResult) (int64, error) {
	if result == nil {
		return 0, errors.New("relay returned an empty encrypted-message response")
	}
	if result.IsError {
		return 0, errors.New("relay rejected encrypted-message delivery; it remains in the local outbox")
	}
	messageID, ok := relayMessageID(result)
	if !ok {
		return 0, errors.New("relay accepted message without a valid message ID; it remains in the local outbox")
	}
	return messageID, nil
}

// incompleteApplicationDelivery retains locally pending state after an invalid relay response.
func incompleteApplicationDelivery(result *mcp.CallToolResult, err error) (*mcp.CallToolResult, error) {
	if result != nil && !result.IsError {
		return addHistoryCacheWarning(result), err
	}
	return result, err
}

// relayMessageID extracts a positive message identifier from the relay's structured response.
func relayMessageID(result *mcp.CallToolResult) (int64, bool) {
	if result == nil || result.StructuredContent == nil {
		return 0, false
	}
	encoded, err := json.Marshal(result.StructuredContent)
	if err != nil {
		return 0, false
	}
	var output map[string]any
	if err := json.Unmarshal(encoded, &output); err != nil {
		return 0, false
	}
	messageID, ok := jsonInteger(output["id"])
	return messageID, ok && messageID > 0
}

// addHistoryCacheWarning tells callers not to resend an already accepted relay message.
func addHistoryCacheWarning(result *mcp.CallToolResult) *mcp.CallToolResult {
	result.Content = append(result.Content, &mcp.TextContent{
		Text: "The relay accepted this message, but this installation could not cache its sent history. Do not resend it; older sent history may be unavailable here.",
	})
	return result
}

// envelopeArguments builds the relay send, naming the target session the
// message was encrypted for, if any.
func envelopeArguments(message ApplicationMessageDelivery) map[string]any {
	arguments := map[string]any{
		"conversation_id": message.ConversationID,
		"idempotency_key": message.IdempotencyKey,
		"ciphertext":      base64.StdEncoding.EncodeToString(message.Ciphertext),
	}
	if target := sendRoutes.Get(message.IdempotencyKey); target > 0 {
		arguments["target_session_id"] = target
	}
	return arguments
}
