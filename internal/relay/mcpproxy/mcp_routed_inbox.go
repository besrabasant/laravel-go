// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// mcpRoutedInbox (adapter) reads the routed items and pending questions
// through the relay's MCP tools.
type mcpRoutedInbox struct {
	remote *mcp.ClientSession
}

// PendingQuestions lists the question messages this window must show its
// user; a failed listing has none.
func (inbox mcpRoutedInbox) PendingQuestions(ctx context.Context) map[int64]bool {
	listing, err := callStructured(ctx, inbox.remote, "list_session_requests", map[string]any{"role": "requester", "status": "pending"})
	questions := map[int64]bool{}
	requests, _ := listing["requests"].([]any)
	for _, raw := range requests {
		request, _ := raw.(map[string]any)
		if id, ok := jsonInteger(request["question_message_id"]); ok && err == nil {
			questions[id] = true
		}
	}
	return questions
}

// RoutedItems lists the pending inbox items the relay shows this session.
func (inbox mcpRoutedInbox) RoutedItems(ctx context.Context) ([]routedItem, error) {
	result, err := inbox.remote.CallTool(ctx, &mcp.CallToolParams{Name: "read_inbox", Arguments: map[string]any{"limit": 100}})
	if err != nil || result.IsError {
		return nil, fmt.Errorf("read the relay inbox: %w", err)
	}
	var listing struct {
		Messages []routedItem `json:"messages"`
	}
	encoded, _ := json.Marshal(result.StructuredContent)
	return listing.Messages, json.Unmarshal(encoded, &listing)
}
