// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// acknowledgeMessage asks the relay to mark one already processed message as received.
func acknowledgeMessage(ctx context.Context, remote *mcp.ClientSession, messageID int64) error {
	result, err := remote.CallTool(ctx, &mcp.CallToolParams{
		Name:      "acknowledge_message",
		Arguments: map[string]any{"message_id": messageID},
	})
	if err != nil {
		return err
	}
	if result.IsError {
		return errors.New("relay refused to acknowledge processed message")
	}
	return nil
}

// acknowledgeDecryptedMessage persists a receipt locally only after relay acknowledgement succeeds.
func acknowledgeDecryptedMessage(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	messageID, err := decodeAcknowledgementRequest(request)
	if err != nil {
		return nil, err
	}
	result, err := forwardMessageAcknowledgement(ctx, remote, request)
	if err != nil || result == nil || result.IsError {
		return result, err
	}
	if err := crypto.AcknowledgeMessage(ctx, messageID); err != nil {
		return toolFailure(result, fmt.Errorf("record acknowledged encrypted message locally: %w", err)), nil
	}
	return result, nil
}

// decodeAcknowledgementRequest requires a positive relay message ID.
func decodeAcknowledgementRequest(request *mcp.CallToolRequest) (int64, error) {
	var arguments map[string]any
	if err := json.Unmarshal(request.Params.Arguments, &arguments); err != nil {
		return 0, errors.New("message ID must be positive")
	}
	messageID, ok := jsonInteger(arguments["message_id"])
	if !ok || messageID <= 0 {
		return 0, errors.New("message ID must be positive")
	}
	return messageID, nil
}

// forwardMessageAcknowledgement preserves the caller's authenticated relay request metadata.
func forwardMessageAcknowledgement(ctx context.Context, remote *mcp.ClientSession, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return remote.CallTool(ctx, &mcp.CallToolParams{
		Name: request.Params.Name, Arguments: request.Params.Arguments,
		Meta: request.Params.Meta, InputResponses: request.Params.InputResponses,
		RequestState: request.Params.RequestState,
	})
}

// authenticatedAgentID returns the relay-verified numeric identity for this MCP connection.
func authenticatedAgentID(ctx context.Context, remote *mcp.ClientSession) (int64, error) {
	id, _, err := authenticatedAgent(ctx, remote)
	return id, err
}

// authenticatedAgentName returns the relay-verified display name for this MCP connection.
func authenticatedAgentName(ctx context.Context, remote *mcp.ClientSession) (string, error) {
	_, name, err := authenticatedAgent(ctx, remote)
	return name, err
}

// authenticatedAgent validates the relay identity response before using it for routing decisions.
func authenticatedAgent(ctx context.Context, remote *mcp.ClientSession) (int64, string, error) {
	result, err := remote.CallTool(ctx, &mcp.CallToolParams{Name: "who_am_i", Arguments: map[string]any{}})
	if err != nil {
		return 0, "", err
	}
	if result.IsError {
		return 0, "", errors.New("relay refused the authenticated identity request")
	}
	return decodeAuthenticatedAgent(result.StructuredContent)
}

// decodeAuthenticatedAgent validates the who_am_i payload used for identity decisions.
func decodeAuthenticatedAgent(value any) (int64, string, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return 0, "", err
	}
	var identity struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(encoded, &identity); err != nil || identity.ID <= 0 || strings.TrimSpace(identity.Name) == "" {
		return 0, "", errors.New("relay returned an invalid authenticated identity")
	}
	return identity.ID, identity.Name, nil
}

// toolFailure clears potentially stale success data before returning a structured MCP error.
func toolFailure(result *mcp.CallToolResult, err error) *mcp.CallToolResult {
	result.StructuredContent = nil
	result.Content = nil
	result.SetError(err)
	return result
}

// jsonInteger accepts integral JSON numbers without truncating fractional values.
func jsonInteger(value any) (int64, bool) {
	number, ok := value.(float64)
	if !ok || number != float64(int64(number)) {
		return 0, false
	}
	return int64(number), true
}
