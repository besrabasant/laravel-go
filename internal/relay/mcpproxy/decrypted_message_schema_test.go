// SPDX-License-Identifier: MIT
// Version: 1.0.1

package mcpproxy

import (
	"encoding/json"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay"
)

// relayInboxSchema mirrors the relay's read_inbox output schema.
type relayInboxSchema struct {
	Messages []relay.Message `json:"messages"`
}

// TestDecryptedMessagesMatchTheAdvertisedSchema proves a decrypted message,
// with the proven sender, history and transcript fields, and the read's
// note validate against the read tools' advertised output schema.
func TestDecryptedMessagesMatchTheAdvertisedSchema(t *testing.T) {
	base, err := jsonschema.For[relayInboxSchema](nil)
	if err != nil {
		t.Fatal(err)
	}
	registered := false
	tool := configureRelayTool(&mcp.Tool{Name: "read_inbox", OutputSchema: base}, fakeMLSClient{}, &registered)
	resolved := resolveSchema(t, tool.OutputSchema)
	message := map[string]any{"id": 1, "conversation_id": 2, "sender_id": 3, "idempotency_key": "k", "protocol_version": "mls-v1-decrypted", "body": "hi", "created_at": "2026-12-07T00:00:00Z", "mls_sender_identity": "codex:bob", "mls_sender_fingerprint": "ab", "history_status": "x", "transcript_for_user": `From bob: "hi"`}
	if err := resolved.Validate(map[string]any{"messages": []any{message}, "note_for_agent": readNote}); err != nil {
		t.Fatalf("decrypted message rejected: %v", err)
	}
}

// resolveSchema converts an advertised schema back into a validator.
func resolveSchema(t *testing.T, schema any) *jsonschema.Resolved {
	t.Helper()
	var typed jsonschema.Schema
	raw, err := json.Marshal(schema)
	if err != nil || json.Unmarshal(raw, &typed) != nil {
		t.Fatalf("decode schema: %v", err)
	}
	resolved, err := typed.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}
