// SPDX-License-Identifier: MIT
// Version: 1.0.0

package providersession

import (
	"os"
	"path/filepath"
	"testing"
)

// fakeLiveness treats exactly one PID and start time as running.
type fakeLiveness struct {
	pid   int
	start string
}

// Running matches the scripted live process.
func (liveness fakeLiveness) Running(pid int, start string) bool {
	return pid == liveness.pid && start == liveness.start
}

// TestClaudeRegistryMatchesOnlyLiveOwner ignores stale entries and PIDs
// reused by another process.
func TestClaudeRegistryMatchesOnlyLiveOwner(t *testing.T) {
	directory := t.TempDir()
	writeRegistryEntry(t, directory, "100.json", `{"pid":100,"sessionId":"open-session","procStart":"42"}`)
	writeRegistryEntry(t, directory, "200.json", `{"pid":200,"sessionId":"stale-session","procStart":"7"}`)
	writeRegistryEntry(t, directory, "300.json", `{"pid":100,"sessionId":"reused-pid","procStart":"41"}`)
	probe := ClaudeSessionRegistryProbe{directory: directory, liveness: fakeLiveness{pid: 100, start: "42"}}
	for id, want := range map[SessionID]bool{"open-session": true, "stale-session": false, "reused-pid": false, "unknown": false} {
		if open, err := probe.SessionOpen(id); err != nil || open != want {
			t.Errorf("%s: open = %v, err = %v, want %v", id, open, err, want)
		}
	}
}

// TestClaudeRegistryToleratesMissingAndMalformedEntries keeps delivery
// going when the registry is absent or its format changes.
func TestClaudeRegistryToleratesMissingAndMalformedEntries(t *testing.T) {
	missing := ClaudeSessionRegistryProbe{directory: filepath.Join(t.TempDir(), "absent"), liveness: fakeLiveness{}}
	if open, err := missing.SessionOpen("any"); err != nil || open {
		t.Fatalf("missing registry: open = %v, err = %v", open, err)
	}
	directory := t.TempDir()
	writeRegistryEntry(t, directory, "100.json", `not json`)
	probe := ClaudeSessionRegistryProbe{directory: directory, liveness: fakeLiveness{pid: 100, start: "1"}}
	if open, err := probe.SessionOpen("any"); err != nil || open {
		t.Fatalf("malformed registry: open = %v, err = %v", open, err)
	}
}

// TestParseSessionIDRejectsPathComponents keeps stored IDs from escaping
// the marker directory.
func TestParseSessionIDRejectsPathComponents(t *testing.T) {
	for _, raw := range []string{"", "../x", "a/b", ".lock", "a b"} {
		if _, err := ParseSessionID(raw); err == nil {
			t.Errorf("ParseSessionID(%q) accepted an unsafe ID", raw)
		}
	}
	if _, err := ParseSessionID("078a476b-8a7f-49c6-9bf5-a9ba3d16c24f"); err != nil {
		t.Fatal(err)
	}
}

// writeRegistryEntry writes one fake registry file.
func writeRegistryEntry(t *testing.T, directory, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(directory, name), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

// TestClaudeRegistryOwnerPIDNamesTheLiveProcess returns the process that
// has the session open, which live delivery uses to find its bridge.
func TestClaudeRegistryOwnerPIDNamesTheLiveProcess(t *testing.T) {
	directory := t.TempDir()
	writeRegistryEntry(t, directory, "100.json", `{"pid":100,"sessionId":"open-session","procStart":"42"}`)
	probe := ClaudeSessionRegistryProbe{directory: directory, liveness: fakeLiveness{pid: 100, start: "42"}}
	if pid, err := probe.OwnerPID("open-session"); err != nil || pid != 100 {
		t.Fatalf("owner = %d, %v", pid, err)
	}
	if pid, err := probe.OwnerPID("other"); err != nil || pid != 0 {
		t.Fatalf("owner of unknown session = %d, %v", pid, err)
	}
}
