// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestScopedBridgeListsOnlyCommunicationTools hides every other relay and
// local tool, including conversation creation and identity operations.
func TestScopedBridgeListsOnlyCommunicationTools(t *testing.T) {
	listed, err := connectScopedBridge(t, newScopeRelay()).ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(listed.Tools))
	for _, tool := range listed.Tools {
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	want := slices.Sorted(slices.Values(autonomousRelayTools))
	if !slices.Equal(names, want) {
		t.Fatalf("scoped bridge lists %v, want %v", names, want)
	}
}

// refusedScopedCalls name another conversation or an unlisted tool.
var refusedScopedCalls = map[string]string{
	"send_message":        `{"conversation_id":10,"idempotency_key":"k","body":"hi"}`,
	"read_conversation":   `{"conversation_id":9,"conversation_id":10}`,
	"acknowledge_message": `{"message_id":42}`,
	"create_conversation": `{"kind":"direct","agent_ids":[3]}`,
	"list_agents":         `{}`,
}

// TestScopedBridgeRefusesOtherConversations refuses every call that names
// another conversation, an unlisted tool, or an ambiguous key, and never
// lets it reach the relay.
func TestScopedBridgeRefusesOtherConversations(t *testing.T) {
	relay := newScopeRelay()
	session := connectScopedBridge(t, relay)
	for name, arguments := range refusedScopedCalls {
		assertScopedCall(t, session, name, arguments, true)
	}
	assertScopedCall(t, session, "read_conversation", `{"Conversation_ID":10,"conversation_id":9}`, true)
	assertScopedCall(t, session, "acknowledge_message", `{"message_id":99}`, true)
	for _, name := range []string{"send_encrypted_message", "read_conversation", "acknowledge_message", "create_conversation", "list_agents"} {
		if calls := relay.callsTo(name); len(calls) != 0 {
			t.Errorf("refused %s reached the relay: %s", name, calls)
		}
	}
}

// TestScopedBridgeServesItsConversationCanonically forwards calls for the
// scoped conversation with the checked value as the only key.
func TestScopedBridgeServesItsConversationCanonically(t *testing.T) {
	relay := newScopeRelay()
	session := connectScopedBridge(t, relay)
	assertScopedCall(t, session, "read_conversation", `{"conversation_id":10,"conversation_id":9}`, false)
	assertScopedCall(t, session, "acknowledge_message", `{"message_id":41}`, false)
	assertScopedCall(t, session, "send_message", `{"conversation_id":9,"idempotency_key":"k","body":"hi"}`, false)
	assertForwardedConversation(t, relay.callsTo("read_conversation"), 9)
	assertForwardedConversation(t, relay.callsTo("send_encrypted_message"), 9)
	if calls := relay.callsTo("acknowledge_message"); len(calls) != 1 || !strings.Contains(string(calls[0]), "41") {
		t.Fatalf("acknowledgements = %s", calls)
	}
}

// TestScopedBridgeFiltersInbox shows only the scoped conversation's message.
func TestScopedBridgeFiltersInbox(t *testing.T) {
	result := callScopedTool(t, connectScopedBridge(t, newScopeRelay()), "read_inbox", `{}`)
	_, messages, err := decodeRelayReadResponse(result.StructuredContent)
	if err != nil || len(messages) != 1 {
		t.Fatalf("scoped inbox = %v, %v; want only message 41", messages, err)
	}
	if id, _ := jsonInteger(messages[0].(map[string]any)["id"]); id != 41 {
		t.Fatalf("scoped inbox shows message %d", id)
	}
}

// TestOnlyConversationRequiresAutonomousChildMarker refuses the scope option
// for bridges the watcher did not start, negative IDs, and a conversation
// without its peer or the reverse.
func TestOnlyConversationRequiresAutonomousChildMarker(t *testing.T) {
	if (SecureBridgeOptions{OnlyConversation: 9, OnlyPeer: 12}).validate() == nil {
		t.Fatal("conversation scope accepted without the autonomous-child marker")
	}
	t.Setenv(autonomousChildEnvironment, "1")
	for _, invalid := range []SecureBridgeOptions{{OnlyConversation: -1, OnlyPeer: 12}, {OnlyConversation: 9}, {OnlyPeer: 12}} {
		if invalid.validate() == nil {
			t.Errorf("accepted %+v", invalid)
		}
	}
	if (SecureBridgeOptions{OnlyConversation: 9, OnlyPeer: 12}).validate() != nil {
		t.Fatal("conversation scope refused for a reply-turn child")
	}
}

// TestClaudeForkDenyListCoversEveryOtherBridgeTool keeps the deny list in
// step with the tools an unscoped secure bridge lists.
func TestClaudeForkDenyListCoversEveryOtherBridgeTool(t *testing.T) {
	remote := connectInvitationRelay(t, newScopeRelay().server())
	server, err := NewSecureForwardingServer(t.Context(), remote, fakeMLSClient{})
	if err != nil {
		t.Fatal(err)
	}
	listed, err := connectInMemoryClient(t, server).ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range listed.Tools {
		if !slices.Contains(autonomousRelayTools, tool.Name) && !slices.Contains(claudeForkDeniedRelayTools, tool.Name) {
			t.Errorf("bridge tool %q is neither allowed nor denied in Claude forks", tool.Name)
		}
	}
}

// callScopedTool calls a tool with raw JSON arguments.
func callScopedTool(t *testing.T, session *mcp.ClientSession, name, arguments string) *mcp.CallToolResult {
	t.Helper()
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: json.RawMessage(arguments)})
	if err != nil {
		t.Fatalf("%s(%s): %v", name, arguments, err)
	}
	return result
}

// assertScopedCall checks whether a call was refused as a tool error.
func assertScopedCall(t *testing.T, session *mcp.ClientSession, name, arguments string, wantRefused bool) {
	t.Helper()
	if result := callScopedTool(t, session, name, arguments); result.IsError != wantRefused {
		t.Errorf("%s(%s) refused = %v, want %v", name, arguments, result.IsError, wantRefused)
	}
}

// assertForwardedConversation checks one relay call carried exactly the
// given conversation_id.
func assertForwardedConversation(t *testing.T, calls []json.RawMessage, conversation int64) {
	t.Helper()
	var arguments map[string]any
	if len(calls) != 1 || json.Unmarshal(calls[0], &arguments) != nil {
		t.Fatalf("relay calls = %s", calls)
	}
	if id, _ := jsonInteger(arguments["conversation_id"]); id != conversation {
		t.Fatalf("relay received conversation %v, want %d", arguments["conversation_id"], conversation)
	}
}
