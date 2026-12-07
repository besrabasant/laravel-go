// SPDX-License-Identifier: MIT
// Version: 1.0.0

package processdoctor

import (
	"testing"
	"time"
)

// newTestDoctor wires a doctor to fakes with two process samples.
func newTestDoctor(first, second []ProcessSnapshot, locks []HeldLock, processes *fakeProcesses) (ProcessDoctor, *fakeClock) {
	clock := &fakeClock{now: testStart.Add(72 * time.Hour)}
	return NewProcessDoctor(DoctorPorts{
		Processes: &fakeProcessTable{samples: [][]ProcessSnapshot{first, second}},
		Identity:  processes, Signals: processes, Locks: fakeLockTable{locks: locks}, Clock: clock,
	}), clock
}

// TestDiagnoseSeparatesStoppableFromReportOnly covers the four process
// situations: detached and idle, detached and busy, reparented daemon, and
// attached.
func TestDiagnoseSeparatesStoppableFromReportOnly(t *testing.T) {
	first, second := diagnosisSamples()
	locks := []HeldLock{{Kind: LockAntigravityPresence, Name: "conversation-a", Holder: 10}}
	doctor, clock := newTestDoctor(first, second, locks, newFakeProcesses(nil))
	report, err := doctor.Diagnose()
	if err != nil {
		t.Fatal(err)
	}
	assertStoppable(t, report, map[ProcessID]bool{10: true, 20: false, 30: false})
	if len(report.Attached) != 1 || report.Suspects[0].PresenceLocks[0] != "conversation-a" || clock.slept != idleSampleWindow {
		t.Fatalf("report = %+v, slept %s", report, clock.slept)
	}
}

// diagnosisSamples returns two samples in which PID 20 used CPU.
func diagnosisSamples() (first, second []ProcessSnapshot) {
	first = []ProcessSnapshot{
		testSnapshot(10, TerminalGone, ParentUserManager, time.Second),
		testSnapshot(20, TerminalGone, ParentProcess, time.Second),
		testSnapshot(30, TerminalNone, ParentUserManager, time.Second),
		testSnapshot(40, TerminalAttached, ParentProcess, time.Second),
	}
	second = append([]ProcessSnapshot(nil), first...)
	second[1].CPUTime += 500 * time.Millisecond
	return first, second
}

// TestRestartedProcessIsNotCalledIdle refuses to compare CPU time across a
// reused PID.
func TestRestartedProcessIsNotCalledIdle(t *testing.T) {
	first := []ProcessSnapshot{testSnapshot(10, TerminalGone, ParentInit, time.Second)}
	second := []ProcessSnapshot{testSnapshot(10, TerminalGone, ParentInit, 0)}
	second[0].StartedAt = testStart.Add(time.Minute)
	doctor, _ := newTestDoctor(first, second, nil, newFakeProcesses(nil))
	report, _ := doctor.Diagnose()
	assertStoppable(t, report, map[ProcessID]bool{10: false})
}

// assertStoppable checks the suspects and their stoppable flags.
func assertStoppable(t *testing.T, report Report, want map[ProcessID]bool) {
	t.Helper()
	if len(report.Suspects) != len(want) {
		t.Fatalf("suspects = %+v, want %v", report.Suspects, want)
	}
	for _, suspect := range report.Suspects {
		if stoppable, listed := want[suspect.Process.PID]; !listed || stoppable != suspect.Stoppable() {
			t.Errorf("PID %d stoppable = %v, want %v", suspect.Process.PID, suspect.Stoppable(), stoppable)
		}
	}
}
