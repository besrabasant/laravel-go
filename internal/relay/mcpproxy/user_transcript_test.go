// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"encoding/json"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// connectTranscriptBridge serves an unscoped secure bridge over the fake
// relay, whose roster is this agent and Codex.
func connectTranscriptBridge(t *testing.T) *mcp.ClientSession {
	t.Helper()
	server, err := NewSecureForwardingServer(t.Context(), connectInvitationRelay(t, newScopeRelay().server()), fakeMLSClient{})
	if err != nil {
		t.Fatal(err)
	}
	return connectInMemoryClient(t, server)
}

// callForOutput calls a bridge tool and returns its structured result as
// sent over the wire.
func callForOutput(t *testing.T, session *mcp.ClientSession, name string, arguments map[string]any) map[string]any {
	t.Helper()
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: arguments})
	if err != nil || result.IsError {
		t.Fatalf("%s failed: %v %+v", name, err, result)
	}
	var output map[string]any
	raw, _ := json.Marshal(result.StructuredContent)
	if json.Unmarshal(raw, &output) != nil {
		t.Fatalf("%s returned %s", name, raw)
	}
	return output
}

// advertisedSchema returns the output schema the bridge lists for a tool.
func advertisedSchema(t *testing.T, session *mcp.ClientSession, name string) any {
	t.Helper()
	listed, err := session.ListTools(t.Context(), &mcp.ListToolsParams{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range listed.Tools {
		if tool.Name == name {
			return tool.OutputSchema
		}
	}
	t.Fatalf("%s not listed", name)
	return nil
}

// TestSendShowsTheUserATranscriptAndNoCiphertext names the recipient from
// the roster, keeps the identifiers for the agent, drops ciphertext,
// protocol and status, and matches the advertised schema.
func TestSendShowsTheUserATranscriptAndNoCiphertext(t *testing.T) {
	session := connectTranscriptBridge(t)
	output := callForOutput(t, session, "send_message", map[string]any{"conversation_id": 9, "idempotency_key": "k", "body": "hi there"})
	if output["transcript_for_user"] != "**To Codex:**\n\n> hi there" || output["note_for_agent"] != sentNote || output["id"] != float64(77) {
		t.Fatalf("send result = %v", output)
	}
	for _, hidden := range []string{"ciphertext", "protocol_version", "sender_id", "sent"} {
		if _, found := output[hidden]; found {
			t.Errorf("send result keeps %s", hidden)
		}
	}
	if err := resolveSchema(t, advertisedSchema(t, session, "send_message")).Validate(output); err != nil {
		t.Fatalf("send result breaks its schema: %v", err)
	}
}

// TestReadShowsEachMessageAsATranscript names an unproven sender from the
// relay directory and adds the note once per read.
func TestReadShowsEachMessageAsATranscript(t *testing.T) {
	output := callForOutput(t, connectTranscriptBridge(t), "read_inbox", map[string]any{})
	messages, _ := output["messages"].([]any)
	if len(messages) != 2 {
		t.Fatalf("read result = %v", output)
	}
	first, _ := messages[0].(map[string]any)
	if first["transcript_for_user"] != "**From Codex:**\n\n> decrypted:application" || output["note_for_agent"] != readNote {
		t.Fatalf("read result = %v", output)
	}
}

// TestTranscriptNamesTheProvenSenderFirst prefers the MLS credential's name
// and falls back to "the other agent".
func TestTranscriptNamesTheProvenSenderFirst(t *testing.T) {
	names := senderNames{loaded: true}
	if got := names.of(map[string]any{mlsSenderIdentityField: "codex:alice", "sender_id": 12}); got != "alice" {
		t.Fatalf("proven sender named %q", got)
	}
	if got := receivedTranscript(names.of(map[string]any{"sender_id": 12}), ""); got != "**From the other agent:** "+unavailableText {
		t.Fatalf("unknown sender line = %q", got)
	}
	if got := sentTranscript([]string{"a", "b", "c"}, "x"); got != "**To a, b and c:**\n\n> x" {
		t.Fatalf("group line = %q", got)
	}
}
