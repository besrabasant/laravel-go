// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay"
)

// registerSessionInput names the provider session a bridge serves.
type registerSessionInput struct {
	ProviderKey string `json:"provider_key" jsonschema:"Stable provider session identity, such as claude:<session-id> or codex:<thread-id>"`
	Name        string `json:"name,omitempty" jsonschema:"Session name the session claims for display"`
	Client      string `json:"client,omitempty" jsonschema:"Client kind: claude, codex or antigravity"`
}

// listSessionsInput names the agent whose sessions to list.
type listSessionsInput struct {
	AgentID int64 `json:"agent_id" jsonschema:"Agent whose registered sessions to list; you or an agent you share a conversation with"`
}

// listSessionsOutput lists an agent's sessions.
type listSessionsOutput struct {
	Sessions []relay.Session `json:"sessions"`
}

// registerSessionTools adds session registration and listing.
func registerSessionTools(server *mcp.Server, handlers toolHandlers) {
	mcp.AddTool[registerSessionInput, relay.IssuedSession](server, &mcp.Tool{Name: "register_session", Description: "Register this bridge's provider session and receive its session ID and a one-time secret for the X-Relay-Session header; registering again rotates the secret"}, handlers.registerSession)
	mcp.AddTool[emptyInput, retireSessionOutput](server, &mcp.Tool{Name: "retire_session", Description: "Revoke this bridge's own session when its window closes; registering it again restores it"}, handlers.retireSession)
	mcp.AddTool[listSessionsInput, listSessionsOutput](server, &mcp.Tool{Name: "list_sessions", Description: "List the registered sessions of an agent, with their claimed names and whether they are online", Annotations: readOnlyAnnotations}, handlers.listSessions)
}

// registerSession registers the caller's session.
func (h toolHandlers) registerSession(ctx context.Context, _ *mcp.CallToolRequest, input registerSessionInput) (*mcp.CallToolResult, relay.IssuedSession, error) {
	id, err := agentID(ctx)
	if err != nil {
		return nil, relay.IssuedSession{}, err
	}
	session, err := h.relay.RegisterSession(ctx, id, input.ProviderKey, input.Name, input.Client)
	return nil, session, toolError(err)
}

// listSessions lists an agent's sessions for the caller.
func (h toolHandlers) listSessions(ctx context.Context, _ *mcp.CallToolRequest, input listSessionsInput) (*mcp.CallToolResult, listSessionsOutput, error) {
	id, err := agentID(ctx)
	if err != nil {
		return nil, listSessionsOutput{}, err
	}
	sessions, err := h.relay.Sessions(ctx, id, input.AgentID)
	return nil, listSessionsOutput{Sessions: sessions}, toolError(err)
}

// retireSessionOutput confirms a retired session.
type retireSessionOutput struct {
	Retired bool `json:"retired"`
}

// retireSession revokes the caller's proven session.
func (h toolHandlers) retireSession(ctx context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, retireSessionOutput, error) {
	id, err := agentID(ctx)
	if err != nil {
		return nil, retireSessionOutput{}, err
	}
	err = h.relay.RetireSession(ctx, id, sessionID(ctx))
	return nil, retireSessionOutput{Retired: err == nil}, toolError(err)
}
