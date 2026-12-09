// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay"
)

// registerMessageTools adds MCP operations for encrypted sends and member removal.
func registerMessageTools(server *mcp.Server, handlers toolHandlers) {
	retrySafe := &mcp.ToolAnnotations{IdempotentHint: true}
	mcp.AddTool[sendEncryptedMessageInput, relay.Message](server, &mcp.Tool{Name: "send_encrypted_message", Description: "Durably store an opaque base64 encoded MLS application, Commit, or Welcome envelope; the relay never decodes or decrypts it", Annotations: retrySafe}, handlers.sendEncryptedMessage)
	mcp.AddTool[removeMemberInput, relay.Message](server, &mcp.Tool{Name: "remove_member", Description: "Atomically store an MLS removal Commit, remove one member, and prevent further delivery to that member; only the conversation creator may do this", Annotations: retrySafe}, handlers.removeMember)
}

// sendEncryptedMessage stores an opaque encrypted MLS envelope for the conversation.
func (h toolHandlers) sendEncryptedMessage(ctx context.Context, _ *mcp.CallToolRequest, input sendEncryptedMessageInput) (*mcp.CallToolResult, relay.Message, error) {
	id, err := agentID(ctx)
	if err != nil {
		return nil, relay.Message{}, err
	}
	route := relay.Route{SenderSession: sessionID(ctx), TargetSession: input.TargetSessionID}
	message, err := h.relay.SendRoutedMessage(ctx, id, input.ConversationID, input.IdempotencyKey, input.Ciphertext, route)
	return nil, message, toolError(err)
}

// removeMember applies an authenticated MLS removal request to a conversation.
func (h toolHandlers) removeMember(ctx context.Context, _ *mcp.CallToolRequest, input removeMemberInput) (*mcp.CallToolResult, relay.Message, error) {
	id, err := agentID(ctx)
	if err != nil {
		return nil, relay.Message{}, err
	}
	message, err := h.relay.RemoveMember(ctx, id, input.ConversationID, input.AgentID, input.IdempotencyKey, input.Ciphertext)
	return nil, message, toolError(err)
}
