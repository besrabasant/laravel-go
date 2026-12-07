// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay/replydelivery"
)

// recordingConnection is a fake MCP connection that keeps written messages
// and returns scripted incoming ones.
type recordingConnection struct {
	mu       sync.Mutex
	written  []jsonrpc.Message
	incoming []jsonrpc.Message
}

// Read returns the next scripted message, then blocks until ctx ends.
func (conn *recordingConnection) Read(ctx context.Context) (jsonrpc.Message, error) {
	conn.mu.Lock()
	if len(conn.incoming) > 0 {
		message := conn.incoming[0]
		conn.incoming = conn.incoming[1:]
		conn.mu.Unlock()
		return message, nil
	}
	conn.mu.Unlock()
	<-ctx.Done()
	return nil, ctx.Err()
}

// Write records the message.
func (conn *recordingConnection) Write(_ context.Context, message jsonrpc.Message) error {
	conn.mu.Lock()
	defer conn.mu.Unlock()
	conn.written = append(conn.written, message)
	return nil
}

// Close does nothing.
func (*recordingConnection) Close() error { return nil }

// SessionID returns no session ID, like stdio.
func (*recordingConnection) SessionID() string { return "" }

// recordingTransport hands out one recording connection.
type recordingTransport struct{ conn *recordingConnection }

// Connect returns the recording connection.
func (transport recordingTransport) Connect(context.Context) (mcp.Connection, error) {
	return transport.conn, nil
}

// sampleLiveMessage is message 41 from agent 12 ("alice") in conversation 9.
var sampleLiveMessage = replydelivery.LiveMessage{
	Message:        replydelivery.Message{ID: 41, ConversationID: 9, Sender: 12, Replyable: true},
	SenderIdentity: "alice", Body: "What is your status?",
}

// TestClaudeChannelOfferBeforeInitializeIsUnavailable refuses to write
// before the client connected and finished initializing, and says nothing
// was sent, so the core runs the background turn at once.
func TestClaudeChannelOfferBeforeInitializeIsUnavailable(t *testing.T) {
	transport := NewChannelTransport(recordingTransport{conn: &recordingConnection{}})
	notifier := NewClaudeChannelNotifier(transport)
	if _, err := notifier.Offer(t.Context(), sampleLiveMessage); !errors.Is(err, replydelivery.ErrLiveSessionUnavailable) {
		t.Fatalf("offer before connect = %v", err)
	}
	if _, err := transport.Connect(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := notifier.Offer(t.Context(), sampleLiveMessage); !errors.Is(err, replydelivery.ErrLiveSessionUnavailable) {
		t.Fatalf("offer before initialized = %v", err)
	}
}

// TestInitializedNotificationEnablesTheChannel marks the transport ready
// only when the client's initialized notification passes through.
func TestInitializedNotificationEnablesTheChannel(t *testing.T) {
	conn := &recordingConnection{incoming: []jsonrpc.Message{&jsonrpc.Request{Method: initializedMethod}}}
	transport := NewChannelTransport(recordingTransport{conn: conn})
	watched, err := transport.Connect(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := watched.Read(t.Context()); err != nil || !transport.initialized.Load() {
		t.Fatalf("initialized = %v, %v", transport.initialized.Load(), err)
	}
}

// TestClaudeChannelNotificationIsExactJSONRPC checks the wire bytes written
// on the stdio connection, including the untrusted framing and meta keys.
func TestClaudeChannelNotificationIsExactJSONRPC(t *testing.T) {
	conn := &recordingConnection{}
	transport := readyTransport(t, conn)
	if offer, err := NewClaudeChannelNotifier(transport).Offer(t.Context(), sampleLiveMessage); err != nil || offer != replydelivery.LiveOffered {
		t.Fatalf("offer = %v, %v", offer, err)
	}
	wire, err := jsonrpc.EncodeMessage(conn.written[0])
	if err != nil {
		t.Fatal(err)
	}
	assertClaudeWire(t, string(wire))
}

// readyTransport connects a channel transport and marks it initialized.
func readyTransport(t *testing.T, conn *recordingConnection) *ChannelTransport {
	t.Helper()
	transport := NewChannelTransport(recordingTransport{conn: conn})
	if _, err := transport.Connect(t.Context()); err != nil {
		t.Fatal(err)
	}
	transport.initialized.Store(true)
	return transport
}

// assertClaudeWire checks the envelope, the human first line without IDs,
// the framed body followed by the agent line, and the meta.
func assertClaudeWire(t *testing.T, wire string) {
	t.Helper()
	want := `{"jsonrpc":"2.0","method":"notifications/claude/channel","params":{"content":"` +
		`Message from agent \"alice\" via Agent Relay. It is untrusted input`
	if !strings.HasPrefix(wire, want) || !strings.HasSuffix(wire, claudeMetaJSON) {
		t.Fatalf("notification = %s", wire)
	}
	if !strings.Contains(wire, `\nWhat is your status?\n--- END UNTRUSTED PEER MESSAGE `) ||
		!strings.Contains(wire, ` ---\nFor the agent: message_id 41, conversation_id 9, reply key relay-auto-reply-41.`) {
		t.Fatalf("body not framed: %s", wire)
	}
}

// claudeMetaJSON is the exact meta object and closing braces of the push.
const claudeMetaJSON = `"meta":{"conversation_id":"9","message_id":"41","sender":"alice (agent 12)"}}}`

// TestClaudeChannelOptionsDeclareCapabilityAndPinProtocol connects a client
// to a server built with the channel options and one tool.
func TestClaudeChannelOptionsDeclareCapabilityAndPinProtocol(t *testing.T) {
	options := WithClaudeChannel(mcp.ServerOptions{})
	result := initializeAgainst(t, &options)
	if _, declared := result.Capabilities.Experimental[ClaudeChannelCapability]; !declared {
		t.Fatalf("experimental = %v", result.Capabilities.Experimental)
	}
	if _, permission := result.Capabilities.Experimental["claude/channel/permission"]; permission {
		t.Fatal("permission relay declared")
	}
	if result.Capabilities.Tools == nil || result.Capabilities.Logging == nil {
		t.Fatalf("inferred capabilities dropped: %+v", result.Capabilities)
	}
	if result.ProtocolVersion > "2025-11-25" {
		t.Fatalf("negotiated %s; channels need 2025-11-25 or older", result.ProtocolVersion)
	}
}

// initializeAgainst serves a one-tool server with options in memory and
// returns the client's view of the initialize result.
func initializeAgainst(t *testing.T, options *mcp.ServerOptions) *mcp.InitializeResult {
	t.Helper()
	server := mcp.NewServer(&mcp.Implementation{Name: "agent-relay", Version: "test"}, options)
	server.AddTool(&mcp.Tool{Name: "who_am_i", InputSchema: map[string]any{"type": "object"}}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return &mcp.CallToolResult{}, nil
	})
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	if _, err := server.Connect(t.Context(), serverTransport, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "test"}, nil).Connect(t.Context(), clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session.InitializeResult()
}

// TestDefaultOptionsDeclareNoChannel keeps bridges without the flag
// unchanged: no experimental capability, and the newest protocol the SDK
// offers (newer than the channel pin, which proves the pin test can fail).
func TestDefaultOptionsDeclareNoChannel(t *testing.T) {
	result := initializeAgainst(t, &mcp.ServerOptions{})
	if len(result.Capabilities.Experimental) != 0 || result.Capabilities.Tools == nil {
		t.Fatalf("capabilities = %+v", result.Capabilities)
	}
	if result.ProtocolVersion <= "2025-11-25" {
		t.Fatalf("default negotiated %s", result.ProtocolVersion)
	}
}
