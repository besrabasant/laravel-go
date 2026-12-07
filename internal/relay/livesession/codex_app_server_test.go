// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build unix

package livesession

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"app/internal/relay/replydelivery"
)

// TestCodexNotifierStartsTurnWithFramedPeerText checks the exact sequence
// the daemon receives, the turn/start body, and that the approval request
// the daemon sends during the turn is never answered.
func TestCodexNotifierStartsTurnWithFramedPeerText(t *testing.T) {
	server := startFakeAppServer(t)
	target := CodexTarget{Thread: "019a5c1e-7a6b-7c2d-9e0f-112233445566", SocketPath: server.socketPath}
	offer, err := NewCodexAppServerNotifier(WebSocketAppServerDialer{}, target, LinkedOwnerOnlySocket{}, windows(1)).Offer(t.Context(), sampleLiveMessage)
	if err != nil || offer != replydelivery.LiveOffered {
		t.Fatalf("offer = %v, %v", offer, err)
	}
	received := server.messages()
	assertMethods(t, received, "initialize", "initialized", "thread/loaded/list", "thread/read", "thread/read", "thread/read", "thread/resume", "turn/start")
	params, _ := received[7]["params"].(map[string]any)
	assertTurnStart(t, params)
}

// assertMethods checks the exact sequence of methods the daemon received:
// none with a jsonrpc member, and no reply to a server request.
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

// assertTurnStart checks the thread and the single framed text input, and
// that nothing is sent as additionalContext, which Codex would keep for the
// thread's later turns.
func assertTurnStart(t *testing.T, raw map[string]any) {
	t.Helper()
	input, _ := json.Marshal(raw["input"])
	var items []codexTextInput
	if err := json.Unmarshal(input, &items); err != nil || len(items) != 1 {
		t.Fatalf("input = %s", input)
	}
	text := items[0].Text
	if raw["threadId"] != "019a5c1e-7a6b-7c2d-9e0f-112233445566" || raw["additionalContext"] != nil || items[0].Type != "text" {
		t.Fatalf("turn/start = %v", raw)
	}
	if !strings.Contains(text, "--- BEGIN UNTRUSTED PEER MESSAGE ") || !strings.Contains(text, "What is your status?") {
		t.Fatalf("text = %q", text)
	}
}

// TestCodexNotifierReportsRefusedTurnAsNotSent turns a JSON-RPC error into
// a not-sent error that never quotes the daemon's message text.
func TestCodexNotifierReportsRefusedTurnAsNotSent(t *testing.T) {
	server := startFakeAppServer(t)
	server.failures["turn/start"] = "thread not loaded"
	target := CodexTarget{Thread: "thread-1", SocketPath: server.socketPath}
	_, err := NewCodexAppServerNotifier(WebSocketAppServerDialer{}, target, LinkedOwnerOnlySocket{}, windows(1)).Offer(t.Context(), sampleLiveMessage)
	if !errors.Is(err, replydelivery.ErrLiveOfferNotSent) || strings.Contains(err.Error(), "thread not loaded") {
		t.Fatalf("refused turn/start = %v", err)
	}
}

// TestCodexRefusesAnOversizedMessage ends the session on a message over the
// read limit before anything reaches the thread.
func TestCodexRefusesAnOversizedMessage(t *testing.T) {
	server := startFakeAppServer(t)
	server.oversized = true
	err := offerToFakeThread(t, server)
	if !errors.Is(err, replydelivery.ErrLiveOfferNotSent) || server.sawMethod("turn/start") {
		t.Fatalf("oversized reply: %v", err)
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
	_, err := NewCodexAppServerNotifier(WebSocketAppServerDialer{}, target, LinkedOwnerOnlySocket{}, windows(1)).Offer(ctx, sampleLiveMessage)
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
