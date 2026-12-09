// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay"
)

// registerKeyPackageTools adds MCP operations for publishing and consuming MLS KeyPackages.
func registerKeyPackageTools(server *mcp.Server, handlers toolHandlers) {
	idempotent := &mcp.ToolAnnotations{IdempotentHint: true}
	mcp.AddTool[publishKeyPackageInput, relay.MLSKeyPackage](server, &mcp.Tool{Name: "publish_key_package", Description: "Publish a signed MLS KeyPackage for one-time use; the relay stores it as opaque public protocol data", Annotations: idempotent}, handlers.publishKeyPackage)
	mcp.AddTool[publishKeyPackageInput, relay.MLSKeyPackage](server, &mcp.Tool{Name: "replace_key_package", Description: "Replace this agent's unused MLS KeyPackages with one newly generated package; consumed packages and conversation history remain unchanged"}, handlers.replaceKeyPackage)
	mcp.AddTool[emptyInput, relay.KeyPackageStock](server, &mcp.Tool{Name: "key_package_stock", Description: "Count this agent's unused MLS KeyPackages; at zero nobody can invite it until it publishes one", Annotations: readOnlyAnnotations}, handlers.keyPackageStock)
	mcp.AddTool[consumeKeyPackageInput, relay.MLSKeyPackage](server, &mcp.Tool{Name: "consume_key_package", Description: "Retrieve and atomically consume the target agent's next unexpired MLS KeyPackage; request_id makes retries return the same package after a client crash", Annotations: idempotent}, handlers.consumeKeyPackage)
}

// publishKeyPackage publishes a signed public MLS KeyPackage for one-time use.
func (h toolHandlers) publishKeyPackage(ctx context.Context, _ *mcp.CallToolRequest, input publishKeyPackageInput) (*mcp.CallToolResult, relay.MLSKeyPackage, error) {
	id, err := agentID(ctx)
	if err != nil {
		return nil, relay.MLSKeyPackage{}, err
	}
	keyPackage, err := h.relay.PublishKeyPackage(ctx, id, input.KeyPackage)
	return nil, keyPackage, toolError(err)
}

// replaceKeyPackage replaces this agent's currently unused MLS KeyPackages.
func (h toolHandlers) replaceKeyPackage(ctx context.Context, _ *mcp.CallToolRequest, input publishKeyPackageInput) (*mcp.CallToolResult, relay.MLSKeyPackage, error) {
	id, err := agentID(ctx)
	if err != nil {
		return nil, relay.MLSKeyPackage{}, err
	}
	keyPackage, err := h.relay.ReplaceKeyPackage(ctx, id, input.KeyPackage)
	return nil, keyPackage, toolError(err)
}

// consumeKeyPackage retrieves one member KeyPackage with an idempotent request ID.
func (h toolHandlers) consumeKeyPackage(ctx context.Context, _ *mcp.CallToolRequest, input consumeKeyPackageInput) (*mcp.CallToolResult, relay.MLSKeyPackage, error) {
	id, err := agentID(ctx)
	if err != nil {
		return nil, relay.MLSKeyPackage{}, err
	}
	keyPackage, err := h.relay.ConsumeKeyPackageRequest(ctx, id, input.ConversationID, input.AgentID, input.RequestID)
	return nil, keyPackage, toolError(err)
}

// keyPackageStock counts the caller's unused KeyPackages.
func (h toolHandlers) keyPackageStock(ctx context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, relay.KeyPackageStock, error) {
	id, err := agentID(ctx)
	if err != nil {
		return nil, relay.KeyPackageStock{}, err
	}
	stock, err := h.relay.KeyPackageStock(ctx, id)
	return nil, stock, toolError(err)
}
