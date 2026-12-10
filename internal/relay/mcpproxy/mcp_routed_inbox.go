// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// mcpRoutedInbox (adapter) reads the routed items and pending questions
// through the relay's MCP tools. It asks read_inbox for IDs only; a relay
// too old to know ids_only rejects the argument, and from then on this
// adapter reads the full inbox, as before, and uses only its IDs.
type mcpRoutedInbox struct {
	remote *mcp.ClientSession
	// fullReads is set once the relay rejected ids_only.
	fullReads *atomic.Bool
}

// newMCPRoutedInbox returns the adapter for remote.
func newMCPRoutedInbox(remote *mcp.ClientSession) mcpRoutedInbox {
	return mcpRoutedInbox{remote: remote, fullReads: &atomic.Bool{}}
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
	if !inbox.fullReads.Load() {
		items, err := inbox.readItems(ctx, map[string]any{"limit": 100, "ids_only": true})
		if !errors.Is(err, errRelayRejectedRead) {
			return items, err
		}
		inbox.fullReads.Store(true)
	}
	return inbox.readItems(ctx, map[string]any{"limit": 100})
}

// readItems calls read_inbox with arguments and decodes the routing fields.
func (inbox mcpRoutedInbox) readItems(ctx context.Context, arguments map[string]any) ([]routedItem, error) {
	result, err := inbox.remote.CallTool(ctx, &mcp.CallToolParams{Name: "read_inbox", Arguments: arguments})
	if err != nil || result.IsError {
		return nil, readFailure(err)
	}
	var listing struct {
		Messages []routedItem `json:"messages"`
	}
	encoded, _ := json.Marshal(result.StructuredContent)
	return listing.Messages, json.Unmarshal(encoded, &listing)
}

// errRelayRejectedRead marks a read_inbox call the relay answered with an
// error, as an older relay does for an argument it does not know, unlike a
// transport failure that a later call may not repeat.
var errRelayRejectedRead = errors.New("the relay rejected the inbox read")

// readFailure classifies a failed read_inbox call.
func readFailure(err error) error {
	var protocolError *jsonrpc.Error
	if err == nil || errors.As(err, &protocolError) {
		return errors.Join(errRelayRejectedRead, err)
	}
	return fmt.Errorf("read the relay inbox: %w", err)
}
