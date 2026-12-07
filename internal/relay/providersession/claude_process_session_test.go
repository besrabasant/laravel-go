// SPDX-License-Identifier: MIT
// Version: 1.0.0

package providersession

import (
	"errors"
	"testing"
)

// TestSessionOfProcessNamesOnlyTheLiveOwnersSession reads the parent's own
// entry and refuses a stale entry or one written for another PID.
func TestSessionOfProcessNamesOnlyTheLiveOwnersSession(t *testing.T) {
	directory := t.TempDir()
	writeRegistryEntry(t, directory, "100.json", `{"pid":100,"sessionId":"open-session","procStart":"42","kind":"interactive"}`)
	writeRegistryEntry(t, directory, "200.json", `{"pid":200,"sessionId":"stale-session","procStart":"7","kind":"interactive"}`)
	writeRegistryEntry(t, directory, "300.json", `{"pid":100,"sessionId":"other-pid","procStart":"42","kind":"interactive"}`)
	probe := ClaudeSessionRegistryProbe{directory: directory, liveness: fakeLiveness{pid: 100, start: "42"}}
	if id, err := probe.SessionOfProcess(100); err != nil || id != "open-session" {
		t.Fatalf("live owner: %q, %v", id, err)
	}
	for _, pid := range []int{200, 300, 400, 0} {
		if _, err := probe.SessionOfProcess(pid); !errors.Is(err, ErrNoClaudeSession) {
			t.Errorf("pid %d: %v", pid, err)
		}
	}
}

// TestSessionOfProcessRefusesNonInteractiveProcesses skips print-mode and
// SDK processes, and entries that do not say what kind they are.
func TestSessionOfProcessRefusesNonInteractiveProcesses(t *testing.T) {
	probe := ClaudeSessionRegistryProbe{directory: t.TempDir(), liveness: fakeLiveness{pid: 100, start: "42"}}
	for _, kind := range []string{`,"kind":"print"`, `,"kind":"sdk"`, ``} {
		writeRegistryEntry(t, probe.directory, "100.json", `{"pid":100,"sessionId":"s","procStart":"42"`+kind+`}`)
		if _, err := probe.SessionOfProcess(100); !errors.Is(err, ErrNoClaudeSession) {
			t.Errorf("entry %q accepted: %v", kind, err)
		}
	}
}
