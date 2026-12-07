// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestAutonomousStateSurvivesRestart checks retry deadlines are durably stored.
func TestAutonomousStateSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "watcher.json")
	deadline := time.Now().Add(time.Minute).UTC().Truncate(time.Second)
	assertAutonomousStateRoundTrip(t, path, deadline)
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

// assertAutonomousStateRoundTrip writes and reloads a retry deadline.
func assertAutonomousStateRoundTrip(t *testing.T, path string, deadline time.Time) {
	t.Helper()
	if err := saveAutonomousState(path, map[int64]time.Time{41: deadline}); err != nil {
		t.Fatal(err)
	}
	state, err := loadAutonomousState(path)
	if err != nil || !state[41].Equal(deadline) {
		t.Fatalf("loaded autonomous retry state = %v, %v", state, err)
	}
}
