// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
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
