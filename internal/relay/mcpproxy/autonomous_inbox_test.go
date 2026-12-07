// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay/replydelivery"
)

// TestInboxMessagesCarryTheRelaySender maps the relay's sender_id to the
// core's sender, which the per-peer fork opt-in depends on.
func TestInboxMessagesCarryTheRelaySender(t *testing.T) {
	result := &mcp.CallToolResult{StructuredContent: map[string]any{"messages": []any{
		map[string]any{"id": 41, "conversation_id": 9, "sender_id": 12, "protocol_version": decryptedMLSProtocol, "body": "hi"},
	}}}
	messages, err := autonomousMessages(result)
	if err != nil {
		t.Fatal(err)
	}
	want := replydelivery.Message{ID: 41, ConversationID: 9, Sender: 12, Replyable: true}
	if converted := replyMessages(messages); len(converted) != 1 || converted[0] != want {
		t.Fatalf("inbox messages = %+v, want %+v", converted, want)
	}
}
