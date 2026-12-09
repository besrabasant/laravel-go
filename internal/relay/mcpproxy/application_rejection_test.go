// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay"
)

// refusedResult is a relay tool error carrying err's message.
func refusedResult(err error) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}
}

// TestOnlyPermanentRefusalsSetAMessageAside sets aside a message sent to a
// conversation the sender cannot reach, but keeps retrying a rate-limited
// or accepted one.
func TestOnlyPermanentRefusalsSetAMessageAside(t *testing.T) {
	for want, result := range map[string]*mcp.CallToolResult{
		"forbidden": refusedResult(relay.ErrForbidden),
		"not_found": refusedResult(relay.ErrNotFound),
		"":          refusedResult(relay.ErrRateLimited),
	} {
		if got := permanentRejection(result); got != want {
			t.Errorf("permanentRejection = %q, want %q", got, want)
		}
	}
	if got := permanentRejection(&mcp.CallToolResult{}); got != "" {
		t.Errorf("accepted result = %q", got)
	}
}
