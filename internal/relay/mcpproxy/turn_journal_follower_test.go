// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"path/filepath"
	"testing"
	"time"

	"app/internal/relay"
	"app/internal/relay/replydelivery"
)

// TestJournalFollowerReportsOnlyNewBackgroundTurns skips entries written
// before it started and live offers, and reports each background turn once.
func TestJournalFollowerReportsOnlyNewBackgroundTurns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "install.turns.json")
	journal := newFileTurnJournal(path, relay.ClientClaude, pinnedSenderNames{})
	record := func(id int64, mode replydelivery.ReplyMode) {
		at := time.Unix(id, 0)
		if err := journal.RecordTurn(replydelivery.TurnRecord{StartedAt: at, FinishedAt: at, MessageID: replydelivery.MessageID(id), ReplyMode: mode, Outcome: replydelivery.OutcomeAcknowledged}); err != nil {
			t.Fatal(err)
		}
	}
	record(1, replydelivery.ReplyModeFresh)
	follower := &TurnJournalFollower{path: path, seen: map[turnKey]bool{}}
	follower.Poll()
	record(2, replydelivery.ReplyModeLive)
	record(3, replydelivery.ReplyModeFresh)
	if fresh := follower.Poll(); len(fresh) != 1 || fresh[0].MessageID != 3 {
		t.Fatalf("fresh = %+v", fresh)
	}
	if again := follower.Poll(); len(again) != 0 {
		t.Fatalf("reported twice: %+v", again)
	}
}
