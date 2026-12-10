// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay"
)

// registerInboxTools adds MCP operations for reading and acknowledging messages.
func registerInboxTools(server *mcp.Server, handlers toolHandlers) {
	mcp.AddTool[inboxInput, inboxOutput](server, &mcp.Tool{Name: "read_inbox", Description: "Read unacknowledged messages in stable order; acknowledge each message after processing it", Annotations: readOnlyAnnotations}, handlers.readInbox)
	mcp.AddTool[historyInput, historyOutput](server, &mcp.Tool{Name: "read_conversation", Description: "Read a member-only conversation history in chronological order using before_id for pagination", Annotations: readOnlyAnnotations}, handlers.readConversation)
	mcp.AddTool[acknowledgeInput, acknowledgeOutput](server, &mcp.Tool{Name: "acknowledge_message", Description: "Acknowledge a message after processing it; repeating the acknowledgement is safe", Annotations: &mcp.ToolAnnotations{IdempotentHint: true}}, handlers.acknowledgeMessage)
}

// readInbox returns unacknowledged encrypted messages for the authenticated
// agent, or with ids_only just their IDs and routing fields.
func (h toolHandlers) readInbox(ctx context.Context, _ *mcp.CallToolRequest, input inboxInput) (*mcp.CallToolResult, inboxOutput, error) {
	id, err := agentID(ctx)
	if err != nil {
		return nil, inboxOutput{}, err
	}
	messages, err := h.inboxMessages(ctx, id, input)
	return nil, inboxOutput{Messages: messages}, toolError(err)
}

// inboxMessages reads the session's or the agent's inbox, or only its
// routing fields when the caller asked for IDs.
func (h toolHandlers) inboxMessages(ctx context.Context, agent int64, input inboxInput) ([]relay.Message, error) {
	session := sessionID(ctx)
	switch {
	case input.IDsOnly:
		return h.relay.InboxIDs(ctx, agent, session, input.Limit)
	case session > 0:
		return h.relay.SessionInbox(ctx, agent, session, input.Limit)
	default:
		return h.relay.Inbox(ctx, agent, input.Limit)
	}
}

// readConversation returns one chronological page from a member conversation.
func (h toolHandlers) readConversation(ctx context.Context, _ *mcp.CallToolRequest, input historyInput) (*mcp.CallToolResult, historyOutput, error) {
	id, err := agentID(ctx)
	if err != nil {
		return nil, historyOutput{}, err
	}
	messages, hasMore, err := h.relay.ConversationHistory(ctx, id, input.ConversationID, input.BeforeID, input.Limit)
	return historyPage(messages, hasMore, err)
}

// historyPage converts a relay history result into its MCP response and cursor.
func historyPage(messages []relay.Message, hasMore bool, err error) (*mcp.CallToolResult, historyOutput, error) {
	if err != nil {
		return nil, historyOutput{}, toolError(err)
	}
	output := historyOutput{Messages: messages, HasMore: hasMore}
	if hasMore && len(messages) > 0 {
		output.NextBeforeID = messages[0].ID
	}
	return nil, output, nil
}

// acknowledgeMessage confirms processing of the specified relay message.
func (h toolHandlers) acknowledgeMessage(ctx context.Context, _ *mcp.CallToolRequest, input acknowledgeInput) (*mcp.CallToolResult, acknowledgeOutput, error) {
	id, err := agentID(ctx)
	if err != nil {
		return nil, acknowledgeOutput{}, err
	}
	if err := h.acknowledge(ctx, id, input.MessageID); err != nil {
		return nil, acknowledgeOutput{}, toolError(err)
	}
	return nil, acknowledgeOutput{Acknowledged: true}, nil
}

// acknowledge acknowledges as the proven session, or for the whole agent.
func (h toolHandlers) acknowledge(ctx context.Context, agent, messageID int64) error {
	if session := sessionID(ctx); session > 0 {
		return h.relay.AcknowledgeAsSession(ctx, agent, session, messageID)
	}
	return h.relay.Acknowledge(ctx, agent, messageID)
}
