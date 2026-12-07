// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"errors"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// scopedSend is a send_message call for the scoped conversation.
const scopedSend = `{"conversation_id":9,"idempotency_key":"k","body":"hi"}`

// TestScopedSendIsRefusedWhenConversationIsNotDirect re-checks the local
// roster before each send: a changed group or an unreadable roster refuses
// the send before it reaches the relay.
func TestScopedSendIsRefusedWhenConversationIsNotDirect(t *testing.T) {
	for _, membership := range []scriptedMembership{{direct: false}, {direct: true, err: errors.New("group not found")}} {
		relay := newScopeRelay()
		assertScopedCall(t, connectScopedBridgeWith(t, relay, membership), "send_message", scopedSend, true)
		if calls := relay.callsTo("send_encrypted_message"); len(calls) != 0 {
			t.Fatalf("membership %+v: refused send reached the relay", membership)
		}
	}
}

// TestScopedBridgeHidesRelayErrorDetail replaces relay error text, which can
// name other conversations' messages, with one generic refusal.
func TestScopedBridgeHidesRelayErrorDetail(t *testing.T) {
	relay := newScopeRelay()
	relay.failures["read_inbox"] = "message 42 in conversation 10 could not be decrypted"
	relay.failures["read_conversation"] = "conversation 10 history unavailable"
	session := connectScopedBridge(t, relay)
	for name, arguments := range map[string]string{"read_inbox": `{}`, "read_conversation": `{"conversation_id":9}`} {
		assertGenericRefusal(t, callScopedTool(t, session, name, arguments))
	}
}

// assertGenericRefusal requires an error result whose only text is the
// generic refusal.
func assertGenericRefusal(t *testing.T, result *mcp.CallToolResult) {
	t.Helper()
	text := toolResultText(result)
	if !result.IsError || text != errRelayRequestFailed.Error() || strings.Contains(text, "conversation 10") {
		t.Fatalf("scoped error result = %v %q", result.IsError, text)
	}
}

// toolResultText joins a result's text content.
func toolResultText(result *mcp.CallToolResult) string {
	var texts []string
	for _, content := range result.Content {
		if text, ok := content.(*mcp.TextContent); ok {
			texts = append(texts, text.Text)
		}
	}
	return strings.Join(texts, "\n")
}
