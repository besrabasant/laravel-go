// SPDX-License-Identifier: MIT
// Version: 1.0.0

package procfs

import (
	"testing"
	"time"

	"app/internal/relay/processdoctor"
)

// nullStdio is a daemon's stdio.
var nullStdio = [3]string{"/dev/null", "/dev/null", "socket:[1]"}

// testProcesses covers each terminal and parent situation.
var testProcesses = []fakeProcess{
	{pid: 1166, parent: 1, state: "S", argv: "/usr/lib/systemd/systemd --user", stdio: nullStdio},
	{pid: 101, parent: 1166, state: "S", argv: "agy", stdio: [3]string{"/dev/pts/10 (deleted)", "/dev/pts/10 (deleted)", "/dev/null"}, startTicks: 500, cpuTicks: 250},
	{pid: 102, parent: 500, terminal: 34819, state: "S", argv: "claude -r", stdio: [3]string{"/dev/pts/3", "/dev/pts/3", "/dev/pts/3"}},
	{pid: 103, parent: 1, state: "S", argv: "/opt/codex app-server", stdio: nullStdio},
	{pid: 104, parent: 500, state: "S", argv: "/usr/bin/node /opt/bin/claude", stdio: [3]string{"/dev/pts/4", "/dev/pts/4", "/dev/pts/4"}},
	{pid: 105, parent: 500, terminal: 34819, state: "S", argv: "/bin/bash", stdio: nullStdio},
	{pid: 106, parent: 1166, state: "Z", argv: "agy", stdio: nullStdio},
}

// wantTerminalAndParent is the expected classification of testProcesses:
// deleted pty, live terminal, daemon, and hung-up terminal.
var wantTerminalAndParent = map[processdoctor.ProcessID][2]int{
	101: {int(processdoctor.TerminalGone), int(processdoctor.ParentUserManager)},
	102: {int(processdoctor.TerminalAttached), int(processdoctor.ParentProcess)},
	103: {int(processdoctor.TerminalNone), int(processdoctor.ParentInit)},
	104: {int(processdoctor.TerminalGone), int(processdoctor.ParentProcess)},
}

// TestProviderProcessesClassifiesTerminalAndParent reads a fake /proc tree.
func TestProviderProcessesClassifiesTerminalAndParent(t *testing.T) {
	table := newFakeProcessTable(t, newFakeProcRoot(t, testProcesses...))
	snapshots, err := table.ProviderProcesses()
	if err != nil {
		t.Fatal(err)
	}
	want := wantTerminalAndParent
	if len(snapshots) != len(want) {
		t.Fatalf("snapshots = %+v", snapshots)
	}
	for _, snapshot := range snapshots {
		if got := [2]int{int(snapshot.Terminal), int(snapshot.Parent)}; got != want[snapshot.PID] {
			t.Errorf("PID %d terminal/parent = %v, want %v", snapshot.PID, got, want[snapshot.PID])
		}
	}
}

// TestSnapshotTimesAndIdentity converts ticks and verifies identity.
func TestSnapshotTimesAndIdentity(t *testing.T) {
	table := newFakeProcessTable(t, newFakeProcRoot(t, testProcesses...))
	snapshot, ok := table.snapshot(101)
	if !ok || snapshot.CPUTime != 2500*time.Millisecond || !snapshot.StartedAt.Equal(fakeBootTime.Add(5*time.Second)) {
		t.Fatalf("snapshot = %+v", snapshot)
	}
	checks := map[processdoctor.ProcessID]time.Time{101: snapshot.StartedAt, 102: snapshot.StartedAt, 106: fakeBootTime, 999: fakeBootTime}
	for pid, startedAt := range checks {
		if running, err := table.Running(pid, startedAt); err != nil || running != (pid == 101) {
			t.Errorf("Running(%d) = %v, %v", pid, running, err)
		}
	}
}
