// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"app/internal/relay/replydelivery"
)

// TestAutonomousStateSurvivesRestart checks retry state is durably stored.
func TestAutonomousStateSurvivesRestart(t *testing.T) {
	state := newJSONDeliveryState(filepath.Join(t.TempDir(), "watcher.json"))
	record := replydelivery.DeliveryRecord{NextAttempt: time.Now().Add(time.Minute).UTC().Truncate(time.Second), UnacknowledgedTurns: 3}
	if err := state.SaveSchedule(replydelivery.DeliverySchedule{41: record}); err != nil {
		t.Fatal(err)
	}
	assertLoadedRecord(t, state, record)
	assertOwnerOnly(t, state.path)
}

// TestAutonomousStateLoadsBareDeadlines keeps state written by earlier
// watchers usable after an upgrade.
func TestAutonomousStateLoadsBareDeadlines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "watcher.json")
	if err := os.WriteFile(path, []byte(`{"53":"2026-12-07T19:00:00Z"}`), 0600); err != nil {
		t.Fatal(err)
	}
	deadline := time.Date(2026, 12, 7, 19, 0, 0, 0, time.UTC)
	schedule, err := newJSONDeliveryState(path).LoadSchedule()
	if err != nil || !schedule[53].NextAttempt.Equal(deadline) || schedule[53].UnacknowledgedTurns != 0 {
		t.Fatalf("loaded legacy state = %v, %v", schedule, err)
	}
}

// TestAutonomousStateRejectsInvalidEntries refuses to guess retry deadlines.
func TestAutonomousStateRejectsInvalidEntries(t *testing.T) {
	for _, content := range []string{`{"0":"2026-12-07T19:00:00Z"}`, `{"5":{"unacknowledged_turns":1}}`, `{"5":7}`} {
		if _, err := decodeDeliverySchedule([]byte(content)); err == nil {
			t.Errorf("state %s was accepted", content)
		}
	}
}

// TestAutonomousSessionsSurviveRestart checks transcript links persist with private permissions.
func TestAutonomousSessionsSurviveRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sessions.json")
	assertAutonomousSessionsRoundTrip(t, path)
}

// assertAutonomousSessionsRoundTrip stores and reloads provider session IDs.
func assertAutonomousSessionsRoundTrip(t *testing.T, path string) {
	t.Helper()
	want := map[int64]string{8: "codex-thread", 9: "claude-session", 10: "antigravity-conversation"}
	if err := saveAutonomousSessions(path, want); err != nil {
		t.Fatal(err)
	}
	assertAutonomousSessionFile(t, path, want)
}

// assertAutonomousSessionFile checks reload integrity and owner-only mode.
func assertAutonomousSessionFile(t *testing.T, path string, want map[int64]string) {
	t.Helper()
	got, err := loadAutonomousSessions(path)
	if err != nil || len(got) != len(want) {
		t.Fatalf("loaded autonomous sessions = %v, %v", got, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	assertAutonomousSessionFileMode(t, info.Mode().Perm())
	assertAutonomousSessionEntries(t, got, want)
}

// assertAutonomousSessionFileMode verifies the session map is readable only by its owner.
func assertAutonomousSessionFileMode(t *testing.T, mode os.FileMode) {
	t.Helper()
	if mode.Perm() != 0600 {
		t.Fatalf("session state file mode = %v, want 0600", mode.Perm())
	}
}

// assertAutonomousSessionEntries verifies every relay conversation keeps its provider thread.
func assertAutonomousSessionEntries(t *testing.T, got, want map[int64]string) {
	t.Helper()
	for conversationID, sessionID := range want {
		if got[conversationID] != sessionID {
			t.Errorf("session for conversation %d = %q, want %q", conversationID, got[conversationID], sessionID)
		}
	}
}

// TestDecodeAutonomousSessionsRejectsInvalidConversationKeys rejects corrupt local mapping data.
func TestDecodeAutonomousSessionsRejectsInvalidConversationKeys(t *testing.T) {
	if _, err := decodeAutonomousSessions([]byte(`{"0":"session"}`)); err == nil {
		t.Fatal("invalid conversation ID was accepted")
	}
}

// assertLoadedRecord reloads message 41 and compares it.
func assertLoadedRecord(t *testing.T, state jsonDeliveryState, expected replydelivery.DeliveryRecord) {
	t.Helper()
	schedule, err := state.LoadSchedule()
	if err != nil || !schedule[41].NextAttempt.Equal(expected.NextAttempt) || schedule[41].UnacknowledgedTurns != expected.UnacknowledgedTurns {
		t.Fatalf("loaded autonomous retry state = %v, %v", schedule, err)
	}
}

// assertOwnerOnly checks a watcher file is readable only by its owner.
func assertOwnerOnly(t *testing.T, path string) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("file mode = %v, %v", info, err)
	}
}
