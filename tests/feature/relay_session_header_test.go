// SPDX-License-Identifier: MIT
// Version: 1.0.0

package feature_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"app/internal/relay/mcpserver"
	"app/services"
	"app/tests"
)

// TestSessionHeaderIsCheckedNotIgnored serves a request with a proven
// session header and refuses one whose secret does not match.
func TestSessionHeaderIsCheckedNotIgnored(t *testing.T) {
	client := tests.NewTestClient(t)
	service := services.From(client.Context()).Relay
	agent, token, err := service.CreateAgent(client.Context(), "Claude Code")
	must(t, err)
	session, err := service.RegisterSession(client.Context(), agent.ID, "claude-session-a", "orchestrator", "claude")
	must(t, err)
	call, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": "read_inbox", "arguments": map[string]any{}}})
	must(t, err)
	authed := client.WithToken(token.Secret).WithHeader("Accept", "application/json, text/event-stream")
	authed.WithHeader(mcpserver.SessionHeader, fmt.Sprintf("%d:%s", session.ID, session.Secret)).
		PostBody("/mcp", "application/json", call).AssertOK()
	authed.WithHeader(mcpserver.SessionHeader, fmt.Sprintf("%d:wrong-secret", session.ID)).
		PostBody("/mcp", "application/json", call).AssertStatus(401)
}
