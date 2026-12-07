// SPDX-License-Identifier: MIT
// Version: 1.0.0

package procfs

import (
	"errors"
	"os/exec"
	"testing"
	"time"

	"app/internal/relay/processdoctor"
)

// TestPidfdSignallerTargetsOnlyTheVerifiedProcess signals the test's own
// child: a wrong start time is refused, the right one stops it.
func TestPidfdSignallerTargetsOnlyTheVerifiedProcess(t *testing.T) {
	child := startOwnSleeper(t)
	table := newSystemProcessTable(t)
	pid, signaller := processdoctor.ProcessID(child.Process.Pid), NewPidfdSignaller(table)
	startedAt := ownChildStart(t, table, child.Process.Pid)
	if err := signaller.Signal(pid, startedAt.Add(time.Hour), processdoctor.StopTerminate); !errors.Is(err, processdoctor.ErrProcessGone) {
		t.Fatalf("wrong identity: err = %v", err)
	}
	if err := signaller.Signal(pid, startedAt, processdoctor.StopTerminate); err != nil {
		t.Fatal(err)
	}
	if err := child.Wait(); err == nil {
		t.Fatal("child exited cleanly although it was terminated")
	}
}

// startOwnSleeper starts a child the test owns and reaps.
func startOwnSleeper(t *testing.T) *exec.Cmd {
	t.Helper()
	child := exec.Command("sleep", "30")
	if err := child.Start(); err != nil {
		t.Skip("sleep unavailable:", err)
	}
	t.Cleanup(func() { _ = child.Process.Kill(); _ = child.Wait() })
	return child
}

// newSystemProcessTable reads the real /proc; tests use it only for their
// own children.
func newSystemProcessTable(t *testing.T) LinuxProcessTable {
	t.Helper()
	table, err := NewLinuxProcessTable("/proc")
	if err != nil {
		t.Fatal(err)
	}
	return table
}

// ownChildStart reads the child's start time as the table reports it.
func ownChildStart(t *testing.T, table LinuxProcessTable, pid int) time.Time {
	t.Helper()
	stat, err := readProcStat("/proc", pid)
	if err != nil {
		t.Fatal(err)
	}
	return table.startedAt(stat)
}
