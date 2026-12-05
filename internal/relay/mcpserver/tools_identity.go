// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay"
)

// registerIdentityTools adds MCP operations for identifying and listing agents.
func registerIdentityTools(server *mcp.Server, handlers toolHandlers) {
	mcp.AddTool[emptyInput, relay.Agent](server, &mcp.Tool{Name: "who_am_i", Description: "Return the authenticated agent identity", Annotations: readOnlyAnnotations}, handlers.whoAmI)
	mcp.AddTool[emptyInput, agentsOutput](server, &mcp.Tool{Name: "list_agents", Description: "List agents provisioned on this relay", Annotations: readOnlyAnnotations}, handlers.listAgents)
}

// whoAmI returns the agent authenticated for the current MCP request.
func (h toolHandlers) whoAmI(ctx context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, relay.Agent, error) {
	id, err := agentID(ctx)
	if err != nil {
		return nil, relay.Agent{}, err
	}
	agent, err := h.relay.Agent(ctx, id)
	return nil, agent, toolError(err)
}

// listAgents returns provisioned agents to an authenticated caller.
func (h toolHandlers) listAgents(ctx context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, agentsOutput, error) {
	if _, err := agentID(ctx); err != nil {
		return nil, agentsOutput{}, err
	}
	agents, err := h.relay.Agents(ctx)
	return nil, agentsOutput{Agents: agents}, toolError(err)
}
