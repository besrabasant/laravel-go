// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay"
)

// registerConversationTools adds MCP operations for creating and listing conversations.
func registerConversationTools(server *mcp.Server, handlers toolHandlers) {
	mcp.AddTool[emptyInput, conversationsOutput](server, &mcp.Tool{Name: "list_conversations", Description: "List conversations this agent belongs to", Annotations: readOnlyAnnotations}, handlers.listConversations)
	mcp.AddTool[createConversationInput, relay.Conversation](server, &mcp.Tool{Name: "create_conversation", Description: "Create a direct conversation or shared room with provisioned agents"}, handlers.createConversation)
}

// listConversations returns conversations for the authenticated agent.
func (h toolHandlers) listConversations(ctx context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, conversationsOutput, error) {
	id, err := agentID(ctx)
	if err != nil {
		return nil, conversationsOutput{}, err
	}
	conversations, err := h.relay.Conversations(ctx, id)
	return nil, conversationsOutput{Conversations: conversations}, toolError(err)
}

// createConversation creates a direct conversation or room for the authenticated agent.
func (h toolHandlers) createConversation(ctx context.Context, _ *mcp.CallToolRequest, input createConversationInput) (*mcp.CallToolResult, relay.Conversation, error) {
	id, err := agentID(ctx)
	if err != nil {
		return nil, relay.Conversation{}, err
	}
	conversation, err := h.relay.CreateConversation(ctx, id, input.Kind, input.Name, input.AgentIDs)
	return nil, conversation, toolError(err)
}
