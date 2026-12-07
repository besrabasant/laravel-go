// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay/replydelivery"
)

// scopeRelayTools are the tool names the fake relay advertises, matching the
// relay server's tool list.
var scopeRelayTools = []string{
	"who_am_i", "list_agents", "create_conversation", "list_conversations", "send_encrypted_message", "publish_key_package",
	"replace_key_package", "consume_key_package", "remove_member", "read_inbox", "read_conversation", "acknowledge_message",
}

// scopeRelay is a fake relay with two pending application messages: 41 in
// conversation 9 and 42 in conversation 10. It records the raw arguments of
// every call it receives, by tool name.
type scopeRelay struct {
	mu    sync.Mutex
	calls map[string][]json.RawMessage
	// failures maps a tool to the error text the relay returns for it.
	failures map[string]string
}

// newScopeRelay returns a fake relay with no recorded calls.
func newScopeRelay() *scopeRelay {
	return &scopeRelay{calls: map[string][]json.RawMessage{}, failures: map[string]string{}}
}

// server registers every relay tool with a handler that records its call.
func (relay *scopeRelay) server() *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "test-relay", Version: "test"}, nil)
	for _, name := range scopeRelayTools {
		server.AddTool(&mcp.Tool{Name: name, InputSchema: map[string]any{"type": "object"}}, relay.handle)
	}
	return server
}

// handle records the call and returns the fake relay's response for it.
func (relay *scopeRelay) handle(_ context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	relay.mu.Lock()
	defer relay.mu.Unlock()
	relay.calls[request.Params.Name] = append(relay.calls[request.Params.Name], request.Params.Arguments)
	if failure, failing := relay.failures[request.Params.Name]; failing {
		result := &mcp.CallToolResult{}
		result.SetError(errors.New(failure))
		return result, nil
	}
	return &mcp.CallToolResult{StructuredContent: scopeRelayResponse(request.Params.Name)}, nil
}

// scopeRelayResponse is the structured result of each fake relay tool;
// list_agents names peer 12 "Codex".
func scopeRelayResponse(name string) any {
	switch name {
	case "who_am_i":
		return map[string]any{"id": 1, "name": "claude-test"}
	case "read_inbox":
		return map[string]any{"messages": []any{scopeRelayMessage(41, 9), scopeRelayMessage(42, 10)}}
	case "read_conversation":
		return map[string]any{"messages": []any{}}
	case "list_agents":
		return map[string]any{"agents": []any{map[string]any{"id": 12, "name": "Codex"}}}
	case "send_encrypted_message":
		return map[string]any{"id": 77, "conversation_id": 9, "sender_id": 1, "idempotency_key": "k",
			"protocol_version": "mls-v1", "ciphertext": "AAAA", "created_at": "2026-12-07T00:00:00Z"}
	}
	return map[string]any{"ok": true, "id": 77}
}

// scopeRelayMessage is one pending MLS application record from peer 12.
func scopeRelayMessage(id, conversation int64) map[string]any {
	return map[string]any{"id": id, "conversation_id": conversation, "sender_id": 12, "protocol_version": "mls-v1",
		"ciphertext": base64.StdEncoding.EncodeToString([]byte("application"))}
}

// callsTo returns the raw arguments the relay received for one tool.
func (relay *scopeRelay) callsTo(name string) []json.RawMessage {
	relay.mu.Lock()
	defer relay.mu.Unlock()
	return append([]json.RawMessage(nil), relay.calls[name]...)
}

// connectScopedBridge serves a secure bridge over the fake relay, limited to
// conversation 9 and sender 12 in a direct group, and returns an agent-side
// client session.
func connectScopedBridge(t *testing.T, relay *scopeRelay) *mcp.ClientSession {
	t.Helper()
	return connectScopedBridgeWith(t, relay, scriptedMembership{direct: true})
}

// connectScopedBridgeWith is [connectScopedBridge] with a scripted roster.
func connectScopedBridgeWith(t *testing.T, relay *scopeRelay, membership scriptedMembership) *mcp.ClientSession {
	t.Helper()
	remote := connectInvitationRelay(t, relay.server())
	server, err := NewSecureForwardingServer(t.Context(), remote, fakeMLSClient{})
	if err != nil {
		t.Fatal(err)
	}
	options := SecureBridgeOptions{OnlyConversation: 9, OnlyPeer: 12}
	restrictToConversation(server, newConversationScope(options, newRelayInboxLookup(remote), membership))
	return connectInMemoryClient(t, server)
}

// scriptedMembership answers the scoped send's roster re-check.
type scriptedMembership struct {
	direct bool
	err    error
}

// IsDirectWith returns the scripted verdict for any conversation and peer.
func (membership scriptedMembership) IsDirectWith(context.Context, replydelivery.ConversationID, replydelivery.PeerID) (bool, error) {
	return membership.direct, membership.err
}

// connectInMemoryClient connects a test client to server for the test's lifetime.
func connectInMemoryClient(t *testing.T, server *mcp.Server) *mcp.ClientSession {
	t.Helper()
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(t.Context(), serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = serverSession.Close() })
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test-agent", Version: "test"}, nil).Connect(t.Context(), clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}
