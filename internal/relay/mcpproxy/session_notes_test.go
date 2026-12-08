// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay/replydelivery"
)

// sampleNote is a note for message 41 from agent 12.
var sampleNote = replydelivery.SessionNote{
	At: time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC), MessageID: 41, ConversationID: 9, Sender: 12,
	Outcome: replydelivery.OutcomeAcknowledged, ReplyMode: replydelivery.ReplyModeFull, LiveFallback: replydelivery.LiveFallbackUnclaimed,
}

// newTestNotesJournal returns a journal in a fresh directory.
func newTestNotesJournal(t *testing.T) sessionNotesJournal {
	t.Helper()
	return sessionNotesJournal{path: filepath.Join(t.TempDir(), "install-1.session-notes.json")}
}

// TestSessionNotesJournalIsBoundedAndTakenOnce checks the limit and that a
// take empties the journal.
func TestSessionNotesJournalIsBoundedAndTakenOnce(t *testing.T) {
	journal := newTestNotesJournal(t)
	for range sessionNotesLimit + 5 {
		if err := journal.append(newSessionNoteEntry(sampleNote)); err != nil {
			t.Fatal(err)
		}
	}
	taken, err := journal.takeAll()
	if err != nil || len(taken) != sessionNotesLimit {
		t.Fatalf("taken %d, err %v", len(taken), err)
	}
	if again, _ := journal.takeAll(); len(again) != 0 {
		t.Fatalf("notes taken twice: %d", len(again))
	}
}

// TestSessionNoteTextNamesIdentifiersOnly checks the note's wording.
func TestSessionNoteTextNamesIdentifiersOnly(t *testing.T) {
	text := newSessionNoteEntry(sampleNote).text()
	for _, part := range []string{"message 41", "agent 12", "(full)", "acknowledged", "live_unclaimed", "not a request"} {
		if !strings.Contains(text, part) {
			t.Fatalf("note %q lacks %q", text, part)
		}
	}
}

// TestSessionNoteMiddlewareAddsNotesToReadResults checks pending notes are
// appended to note_for_agent once, and error results take none.
func TestSessionNoteMiddlewareAddsNotesToReadResults(t *testing.T) {
	journal := newTestNotesJournal(t)
	_ = journal.append(newSessionNoteEntry(sampleNote))
	handler := sessionNoteMiddleware{journal: journal}.wrap(fixedToolResult(false))
	failed, _ := sessionNoteMiddleware{journal: journal}.wrap(fixedToolResult(true))(t.Context(), "tools/call", readInboxCall())
	if note := failed.(*mcp.CallToolResult).StructuredContent.(map[string]any)["note_for_agent"]; note != "show transcript" {
		t.Fatalf("error result changed: %v", note)
	}
	result, _ := handler(t.Context(), "tools/call", readInboxCall())
	note, _ := result.(*mcp.CallToolResult).StructuredContent.(map[string]any)["note_for_agent"].(string)
	if !strings.HasPrefix(note, "show transcript Agent Relay note") {
		t.Fatalf("note_for_agent = %q", note)
	}
	if again, _ := journal.takeAll(); len(again) != 0 {
		t.Fatal("note left pending after it was surfaced")
	}
}

// readInboxCall is a read_inbox call from a session with no client info.
func readInboxCall() *mcp.CallToolRequest {
	return &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Name: "read_inbox"}}
}

// fixedToolResult is a handler returning a read result, failed or not.
func fixedToolResult(failed bool) mcp.MethodHandler {
	return func(context.Context, string, mcp.Request) (mcp.Result, error) {
		result := &mcp.CallToolResult{StructuredContent: map[string]any{"messages": []any{}, "note_for_agent": "show transcript"}, IsError: failed}
		return result, nil
	}
}
