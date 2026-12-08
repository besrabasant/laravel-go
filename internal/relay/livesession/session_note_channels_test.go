// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"testing"
)

// TestRouterForwardsNoteToTheSessionsBridge checks a note reaches the
// registered session's bridge as a note, not as a message offer.
func TestRouterForwardsNoteToTheSessionsBridge(t *testing.T) {
	path, notifier := serveListener(t)
	router := NewClaudeSessionRouter(fixedLocator{sessionID: "registered", pid: 4242}, channelsLaunch(true), "registered", path, OwnerOnlySocket{})
	if err := router.SendNote(t.Context(), "Agent Relay note: handled."); err != nil {
		t.Fatal(err)
	}
	if len(notifier.notes) != 1 || len(notifier.offers) != 0 {
		t.Fatalf("notes %v, offers %d", notifier.notes, len(notifier.offers))
	}
}

// TestNoteFramesAreBounded checks empty and oversized notes are refused.
func TestNoteFramesAreBounded(t *testing.T) {
	long := make([]byte, maxNoteLength+1)
	for _, note := range []string{"", string(long)} {
		if (forwardedOffer{Kind: forwardKindNote, Note: note}).validFrame() {
			t.Fatalf("note of %d bytes accepted", len(note))
		}
	}
	if (forwardedOffer{Kind: "other", Note: "x"}).validFrame() {
		t.Fatal("unknown frame kind accepted")
	}
}

// TestCodexNoteInjectsIntoOpenThread checks the note is injected as an
// assistant item without starting a turn.
func TestCodexNoteInjectsIntoOpenThread(t *testing.T) {
	server := startFakeAppServer(t)
	target := CodexTarget{Thread: "thread-1", SocketPath: server.socketPath}
	if err := NewCodexThreadNoter(WebSocketAppServerDialer{}, target, LinkedOwnerOnlySocket{}).SendNote(t.Context(), "note"); err != nil {
		t.Fatal(err)
	}
	if !server.sawMethod("thread/inject_items") || server.sawMethod("turn/start") {
		t.Fatal("note was not injected, or a turn started")
	}
}

// TestCodexNoteSkipsClosedThread checks a closed thread is never loaded.
func TestCodexNoteSkipsClosedThread(t *testing.T) {
	server := startFakeAppServer(t)
	server.results["thread/loaded/list"] = map[string]any{"data": []string{"another-thread"}}
	target := CodexTarget{Thread: "thread-1", SocketPath: server.socketPath}
	if err := NewCodexThreadNoter(WebSocketAppServerDialer{}, target, LinkedOwnerOnlySocket{}).SendNote(t.Context(), "note"); err == nil || server.sawMethod("thread/inject_items") {
		t.Fatalf("closed thread noted: %v", err)
	}
}
