// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build unix

package livesession

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"app/internal/relay/replydelivery"
)

// fakeAppServer is a JSON-RPC-over-WebSocket server on a temporary Unix
// socket that records every message and answers requests, optionally with
// an error for turn/start. results holds the result per method; methods
// without one get an empty result.
type fakeAppServer struct {
	socketPath string
	failTurn   bool
	silentTurn bool // Never answer turn/start, like a daemon that stalls.
	results    map[string]any
	mu         sync.Mutex
	received   []map[string]any
}

// attendedThreads is the default daemon state: both test threads are open
// and ask the user for approvals.
func attendedThreads() map[string]any {
	return map[string]any{
		"thread/loaded/list": map[string]any{"data": []string{"019a5c1e-7a6b-7c2d-9e0f-112233445566", "thread-1"}},
		"thread/resume":      map[string]any{"approvalPolicy": "on-request", "approvalsReviewer": "user"},
	}
}

// startFakeAppServer listens in a fresh owner-only directory.
func startFakeAppServer(t *testing.T) *fakeAppServer {
	t.Helper()
	server := &fakeAppServer{socketPath: filepath.Join(shortTempDir(t), "app-server-control.sock"), results: attendedThreads()}
	listener, err := net.Listen("unix", server.socketPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() { _ = http.Serve(listener, http.HandlerFunc(server.serve)) }()
	return server
}

// serve upgrades the connection and answers each request in order.
func (server *fakeAppServer) serve(writer http.ResponseWriter, request *http.Request) {
	conn, err := (&websocket.Upgrader{}).Upgrade(writer, request, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	for {
		var message map[string]any
		if conn.ReadJSON(&message) != nil {
			return
		}
		server.record(message)
		if reply := server.reply(message); reply != nil && conn.WriteJSON(reply) != nil {
			return
		}
	}
}

// record keeps one received message.
func (server *fakeAppServer) record(message map[string]any) {
	server.mu.Lock()
	defer server.mu.Unlock()
	server.received = append(server.received, message)
}

// messages returns a copy of what the server received so far.
func (server *fakeAppServer) messages() []map[string]any {
	server.mu.Lock()
	defer server.mu.Unlock()
	return append([]map[string]any(nil), server.received...)
}

// reply answers requests; notifications get no reply.
func (server *fakeAppServer) reply(message map[string]any) map[string]any {
	if message["id"] == nil {
		return nil
	}
	if message["method"] == "turn/start" && server.silentTurn {
		return nil
	}
	if message["method"] == "turn/start" && server.failTurn {
		return map[string]any{"id": message["id"], "error": map[string]any{"code": -32600, "message": "thread not loaded"}}
	}
	result, scripted := server.results[message["method"].(string)]
	if !scripted {
		result = map[string]any{}
	}
	return map[string]any{"id": message["id"], "result": result}
}

// TestCodexNotifierStartsTurnWithUntrustedContext checks the exact
// sequence and the turn/start body the daemon receives.
func TestCodexNotifierStartsTurnWithUntrustedContext(t *testing.T) {
	server := startFakeAppServer(t)
	target := CodexTarget{Thread: "019a5c1e-7a6b-7c2d-9e0f-112233445566", SocketPath: server.socketPath}
	offer, err := NewCodexAppServerNotifier(WebSocketAppServerDialer{}, target, OwnerOnlySocket{}).Offer(t.Context(), sampleLiveMessage)
	if err != nil || offer != replydelivery.LiveOffered {
		t.Fatalf("offer = %v, %v", offer, err)
	}
	received := server.messages()
	assertMethods(t, received, "initialize", "initialized", "thread/loaded/list", "thread/resume", "turn/start")
	assertTurnStart(t, received[4]["params"])
}

// assertMethods checks the exact sequence of methods the daemon received,
// none of them with a jsonrpc member.
func assertMethods(t *testing.T, received []map[string]any, methods ...string) {
	t.Helper()
	if len(received) != len(methods) {
		t.Fatalf("messages = %v", received)
	}
	for index, method := range methods {
		if received[index]["method"] != method || received[index]["jsonrpc"] != nil {
			t.Fatalf("message %d = %v, want %s", index, received[index], method)
		}
	}
}

// assertTurnStart checks the thread, the notice-only input, and that the
// body travels only as untrusted additionalContext.
func assertTurnStart(t *testing.T, raw any) {
	t.Helper()
	encoded, _ := json.Marshal(raw)
	var params codexTurnStart
	if err := json.Unmarshal(encoded, &params); err != nil {
		t.Fatal(err)
	}
	context := params.AdditionalContext[codexContextKey]
	if params.ThreadID != "019a5c1e-7a6b-7c2d-9e0f-112233445566" || context != (codexContextEntry{Kind: "untrusted", Name: "agent-relay", Value: "Sender: alice (agent 12)\n\nWhat is your status?"}) {
		t.Fatalf("turn/start = %s", encoded)
	}
	if len(params.Input) != 1 || params.Input[0].Text != HandlingNotice(sampleLiveMessage) {
		t.Fatalf("input = %+v", params.Input)
	}
}

// TestCodexNotifierReportsRefusedTurnAsNotSent turns a JSON-RPC error into
// a not-sent error that never quotes the daemon's message text.
func TestCodexNotifierReportsRefusedTurnAsNotSent(t *testing.T) {
	server := startFakeAppServer(t)
	server.failTurn = true
	target := CodexTarget{Thread: "thread-1", SocketPath: server.socketPath}
	_, err := NewCodexAppServerNotifier(WebSocketAppServerDialer{}, target, OwnerOnlySocket{}).Offer(t.Context(), sampleLiveMessage)
	if !errors.Is(err, replydelivery.ErrLiveOfferNotSent) || strings.Contains(err.Error(), "thread not loaded") {
		t.Fatalf("refused turn/start = %v", err)
	}
}

// TestCodexTurnWithoutReplyMayHaveStarted keeps an unanswered turn/start
// out of the not-sent class, so the core holds the claim window.
func TestCodexTurnWithoutReplyMayHaveStarted(t *testing.T) {
	server := startFakeAppServer(t)
	server.silentTurn = true
	target := CodexTarget{Thread: "thread-1", SocketPath: server.socketPath}
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	_, err := NewCodexAppServerNotifier(WebSocketAppServerDialer{}, target, OwnerOnlySocket{}).Offer(ctx, sampleLiveMessage)
	if err == nil || errors.Is(err, replydelivery.ErrLiveOfferNotSent) || errors.Is(err, replydelivery.ErrLiveSessionUnavailable) {
		t.Fatalf("unanswered turn/start = %v", err)
	}
}

// TestOwnerOnlySocketRefusesUnsafePaths refuses a regular file and a socket
// in a directory others can write.
func TestOwnerOnlySocketRefusesUnsafePaths(t *testing.T) {
	server := startFakeAppServer(t)
	file := filepath.Join(filepath.Dir(server.socketPath), "plain")
	if os.WriteFile(file, nil, 0600) != nil || (OwnerOnlySocket{}).OwnerOnly(file) == nil {
		t.Fatal("regular file accepted as a socket")
	}
	if err := os.Chmod(filepath.Dir(server.socketPath), 0777); err != nil {
		t.Fatal(err)
	}
	if (OwnerOnlySocket{}).OwnerOnly(server.socketPath) == nil {
		t.Fatal("socket in a world-writable directory accepted")
	}
}
