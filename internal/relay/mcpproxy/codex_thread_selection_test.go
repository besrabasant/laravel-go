// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"errors"
	"testing"

	"app/internal/relay/livesession"
)

// snapshot builds a daemon read with the given loaded and matching threads.
func snapshot(loaded, matches []livesession.CodexThreadID) livesession.CodexThreadSnapshot {
	return livesession.CodexThreadSnapshot{Loaded: loaded, Matches: matches}
}

// TestSelectionPrefersTheNewThreadOverAnEarlierOne covers a new thread B
// whose bridge starts before B is loaded: the earlier thread A in the same
// directory is never chosen, and B needs two reads in a row.
func TestSelectionPrefersTheNewThreadOverAnEarlierOne(t *testing.T) {
	selection := codexThreadSelection{patience: 6}
	only, both := []livesession.CodexThreadID{"A"}, []livesession.CodexThreadID{"A", "B"}
	if _, err := selection.observe(snapshot(only, only)); err == nil {
		t.Fatal("earlier thread chosen at the first read")
	}
	if _, err := selection.observe(snapshot(both, both)); !errors.Is(err, errCodexThreadUnconfirmed) {
		t.Fatalf("new thread chosen after one read: %v", err)
	}
	if id, err := selection.observe(snapshot(both, both)); err != nil || id != "B" {
		t.Fatalf("chose %q, %v", id, err)
	}
}

// TestSelectionAcceptsAnEarlierThreadOnlyAfterPatience waits out the retry
// window before taking the single thread loaded before the bridge started.
func TestSelectionAcceptsAnEarlierThreadOnlyAfterPatience(t *testing.T) {
	selection := codexThreadSelection{patience: 3}
	only := []livesession.CodexThreadID{"A"}
	for read := 1; read < 3; read++ {
		if _, err := selection.observe(snapshot(only, only)); err == nil {
			t.Fatalf("read %d chose the earlier thread", read)
		}
	}
	if id, err := selection.observe(snapshot(only, only)); err != nil || id != "A" {
		t.Fatalf("chose %q, %v", id, err)
	}
}

// TestSelectionRefusesSeveralCandidates registers nothing when two new, or
// two earlier, threads match.
func TestSelectionRefusesSeveralCandidates(t *testing.T) {
	earlier := codexThreadSelection{patience: 1}
	two := []livesession.CodexThreadID{"A", "B"}
	if _, err := earlier.observe(snapshot(two, two)); !errors.Is(err, errCodexThreadAmbiguous) {
		t.Fatalf("two earlier threads: %v", err)
	}
	fresh := codexThreadSelection{patience: 1}
	_, _ = fresh.observe(snapshot(nil, nil))
	if _, err := fresh.observe(snapshot(two, two)); !errors.Is(err, errCodexThreadAmbiguous) {
		t.Fatalf("two new threads: %v", err)
	}
}
