// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"errors"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay/replydelivery"
)

// restrictToConversation applies a [conversationScope] to every request the
// bridge receives when conversation is positive; otherwise the server is
// left unchanged. It wraps the server rather than its tools, so tools added
// later are hidden and refused by default.
func restrictToConversation(server *mcp.Server, lookup messageConversationLookup, conversation replydelivery.ConversationID) {
	if conversation <= 0 {
		return
	}
	scope := conversationScope{conversation: conversation, lookup: lookup}
	server.AddReceivingMiddleware(scope.middleware)
}

// middleware filters tool listings and guards tool calls; other MCP methods
// pass through unchanged.
func (scope conversationScope) middleware(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, request mcp.Request) (mcp.Result, error) {
		switch method {
		case "tools/list":
			return scope.listTools(ctx, next, method, request)
		case "tools/call":
			return scope.callTool(ctx, next, method, request)
		}
		return next(ctx, method, request)
	}
}

// listTools hides every tool without a guard.
func (scope conversationScope) listTools(ctx context.Context, next mcp.MethodHandler, method string, request mcp.Request) (mcp.Result, error) {
	result, err := next(ctx, method, request)
	listing, ok := result.(*mcp.ListToolsResult)
	if err != nil || !ok {
		return result, err
	}
	kept := listing.Tools[:0]
	for _, tool := range listing.Tools {
		if scope.permitsTool(tool.Name) {
			kept = append(kept, tool)
		}
	}
	listing.Tools = kept
	return listing, nil
}

// callTool refuses a call its guard rejects, and limits read_inbox output to
// the scoped conversation. A refusal is a tool error the model can read,
// not a protocol failure.
func (scope conversationScope) callTool(ctx context.Context, next mcp.MethodHandler, method string, request mcp.Request) (mcp.Result, error) {
	call, ok := request.(*mcp.CallToolRequest)
	if !ok || call.Params == nil {
		return nil, errors.New("scoped relay bridge received a malformed tool call")
	}
	if err := scope.authorize(ctx, call.Params); err != nil {
		return refusedToolCall(err), nil
	}
	result, err := next(ctx, method, request)
	if err != nil || call.Params.Name != "read_inbox" {
		return result, err
	}
	return scope.filterInbox(result), nil
}

// filterInbox keeps the scoped conversation's messages and fails closed when
// a successful inbox result cannot be decoded.
func (scope conversationScope) filterInbox(result mcp.Result) mcp.Result {
	inbox, ok := result.(*mcp.CallToolResult)
	if !ok || inbox.IsError {
		return result
	}
	output, messages, err := decodeRelayReadResponse(inbox.StructuredContent)
	if err == nil {
		inbox, err = encodeDecryptedRelayResponse(inbox, output, scope.visibleMessages(messages))
	}
	if err != nil {
		return refusedToolCall(errors.New("scoped relay bridge could not filter the inbox"))
	}
	return inbox
}

// refusedToolCall reports a refusal as a tool error result.
func refusedToolCall(err error) *mcp.CallToolResult {
	result := &mcp.CallToolResult{}
	result.SetError(err)
	return result
}
