// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"app/internal/relay"
	"app/internal/relay/replydelivery"
)

// TestTurnJournalKeepsLastFiftyTurns bounds the local diagnostic history.
func TestTurnJournalKeepsLastFiftyTurns(t *testing.T) {
	journal := newFileTurnJournal(filepath.Join(t.TempDir(), "install.turns.json"), relay.ClientCodex, pinnedSenderNames{})
	for id := 1; id <= turnJournalLimit+10; id++ {
		recordJournalTurn(t, journal, replydelivery.MessageID(id))
	}
	entries := journal.load()
	if len(entries) != turnJournalLimit || entries[0].MessageID != 11 || entries[len(entries)-1].MessageID != 60 {
		t.Fatalf("journal kept %d entries from %d", len(entries), entries[0].MessageID)
	}
	assertOwnerOnly(t, journal.path)
}

// TestTurnJournalStoresOnlyOutcomeMetadata guards against message text or
// model output ever being written to disk.
func TestTurnJournalStoresOnlyOutcomeMetadata(t *testing.T) {
	journal := newFileTurnJournal(filepath.Join(t.TempDir(), "install.turns.json"), relay.ClientCodex, pinnedSenderNames{})
	recordJournalTurn(t, journal, 41)
	keys := storedJournalKeys(t, journal.path)
	allowed := []string{"started_at", "finished_at", "message_id", "conversation_id", "provider", "outcome", "failure_class", "acknowledged", "exit_code", "bridge_error", "reply_mode", "fallback_reason"}
	for _, key := range keys {
		if !slices.Contains(allowed, key) {
			t.Errorf("journal stores unexpected field %q", key)
		}
	}
}

// recordJournalTurn writes one bridge-unavailable turn for a message.
func recordJournalTurn(t *testing.T, journal fileTurnJournal, id replydelivery.MessageID) {
	t.Helper()
	code := 1
	record := replydelivery.TurnRecord{
		StartedAt: time.Now(), FinishedAt: time.Now(), MessageID: id, ConversationID: 9,
		Outcome: replydelivery.OutcomeBridgeUnavailable, FailureClass: replydelivery.FailureBridgeStart,
		ExitCode: &code, BridgeError: "bridge exited",
		ReplyMode: replydelivery.ReplyModeFresh, Fallback: replydelivery.FallbackForkNotStarted,
	}
	if err := journal.RecordTurn(record); err != nil {
		t.Fatal(err)
	}
}

// storedJournalKeys returns the JSON field names of the first stored entry.
func storedJournalKeys(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	var entries []map[string]any
	if err != nil || json.Unmarshal(data, &entries) != nil || len(entries) != 1 {
		t.Fatalf("journal file = %s, %v", data, err)
	}
	keys := make([]string, 0, len(entries[0]))
	for key := range entries[0] {
		keys = append(keys, key)
	}
	return keys
}
