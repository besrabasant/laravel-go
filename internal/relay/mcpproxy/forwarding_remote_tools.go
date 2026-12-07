// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"fmt"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// registerRemoteTools forwards the relay tool list and reports whether send exists.
func registerRemoteTools(ctx context.Context, server *mcp.Server, remote *mcp.ClientSession, crypto MLSClient, lock *sync.Mutex) (bool, error) {
	registered := false
	for tool, err := range remote.Tools(ctx, &mcp.ListToolsParams{}) {
		if err != nil {
			return false, fmt.Errorf("list relay MCP tools: %w", err)
		}
		if shouldHideRelayTool(tool.Name, crypto) {
			continue
		}
		copy := configureRelayTool(tool, crypto, &registered)
		registerForwardedTool(server, remote, crypto, lock, copy)
	}
	return registered, nil
}

// shouldHideRelayTool hides transport operations that agents must not call directly.
func shouldHideRelayTool(name string, crypto MLSClient) bool {
	if crypto == nil {
		return false
	}
	switch name {
	case "send_encrypted_message", "publish_key_package", "replace_key_package", "consume_key_package", "remove_member":
		return true
	default:
		return false
	}
}

// configureRelayTool adjusts secure tool descriptions and records send availability.
func configureRelayTool(tool *mcp.Tool, crypto MLSClient, registered *bool) *mcp.Tool {
	copy := *tool
	if crypto == nil {
		return &copy
	}
	setSecureToolDescription(&copy, registered)
	return &copy
}

// setSecureToolDescription advertises local MLS behavior on intercepted relay tools.
func setSecureToolDescription(tool *mcp.Tool, registered *bool) {
	switch tool.Name {
	case "send_message":
		*registered = true
		tool.Description = "Encrypt the message on this agent host with MLS before sending it to the relay"
	case "create_conversation":
		tool.Description = "Create a relay conversation and automatically establish an MLS group with each member"
	case "read_inbox", "read_conversation":
		tool.Description = "Read relay messages and decrypt MLS envelopes locally; legacy plaintext messages are refused"
		tool.OutputSchema = withBridgeMessageFields(tool.OutputSchema)
	}
}

// registerForwardedTool installs one relay tool with local MLS interception.
func registerForwardedTool(server *mcp.Server, remote *mcp.ClientSession, crypto MLSClient, lock *sync.Mutex, tool *mcp.Tool) {
	server.AddTool(tool, func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return handleForwardedTool(ctx, remote, crypto, lock, request)
	})
}

// handleForwardedTool intercepts protected operations and forwards all other requests.
func handleForwardedTool(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, lock *sync.Mutex, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if crypto != nil {
		result, handled, err := handleSecureRelayTool(ctx, remote, crypto, lock, request)
		if handled || err != nil {
			return result, err
		}
	}
	return forwardRemoteTool(ctx, remote, request)
}

// forwardRemoteTool preserves MCP metadata and request state while proxying a call.
func forwardRemoteTool(ctx context.Context, remote *mcp.ClientSession, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	params := &mcp.CallToolParams{Name: request.Params.Name, Arguments: request.Params.Arguments, Meta: request.Params.Meta, InputResponses: request.Params.InputResponses, RequestState: request.Params.RequestState}
	return remote.CallTool(ctx, params)
}
