// SPDX-License-Identifier: MIT
// Version: 1.0.0

package processdoctor

import (
	"errors"
	"slices"
	"testing"
)

// stoppableReport holds one detached, idle process per PID.
func stoppableReport(pids ...ProcessID) Report {
	report := Report{}
	for _, pid := range pids {
		report.Suspects = append(report.Suspects, Suspect{Process: testSnapshot(pid, TerminalGone, ParentInit, 0), Idle: true})
	}
	return report
}

// TestStopEscalatesToKillForProcessesIgnoringTermAndHup mirrors the
// observed agy that survived SIGTERM and SIGHUP.
func TestStopEscalatesToKillForProcessesIgnoringTermAndHup(t *testing.T) {
	processes := newFakeProcesses(map[ProcessID]StopSignal{10: StopKill, 20: StopTerminate})
	doctor, clock := newTestDoctor(nil, nil, nil, processes)
	actions := doctor.StopOrphans(stoppableReport(10, 20))
	if !slices.Equal(actions[0].Sent, stopEscalation) || actions[0].Result != StopExited {
		t.Fatalf("stubborn process: %+v", actions[0])
	}
	if !slices.Equal(actions[1].Sent, []StopSignal{StopTerminate}) || actions[1].Result != StopExited {
		t.Fatalf("cooperative process: %+v", actions[1])
	}
	if clock.slept != 2*stopGrace+2*stopPollInterval {
		t.Fatalf("waited %s", clock.slept)
	}
}

// TestStopLeavesNonStoppableAndVanishedProcessesAlone never signals a
// process that is only reparented, busy, or already gone.
func TestStopLeavesNonStoppableAndVanishedProcessesAlone(t *testing.T) {
	processes := newFakeProcesses(nil)
	processes.gone[30] = true
	report := stoppableReport(30)
	report.Suspects = append(report.Suspects,
		Suspect{Process: testSnapshot(40, TerminalNone, ParentUserManager, 0), Idle: true},
		Suspect{Process: testSnapshot(50, TerminalGone, ParentInit, 0), Idle: false})
	doctor, _ := newTestDoctor(nil, nil, nil, processes)
	actions := doctor.StopOrphans(report)
	if len(actions) != 1 || actions[0].Result != StopAlreadyGone || len(processes.received) != 0 {
		t.Fatalf("actions = %+v, signals = %v", actions, processes.received)
	}
}

// TestStopReportsSignalFailure keeps permission errors visible.
func TestStopReportsSignalFailure(t *testing.T) {
	processes := newFakeProcesses(nil)
	processes.err = errors.New("operation not permitted")
	doctor, _ := newTestDoctor(nil, nil, nil, processes)
	actions := doctor.StopOrphans(stoppableReport(10))
	if actions[0].Result != StopFailed || actions[0].Err == nil {
		t.Fatalf("action = %+v", actions[0])
	}
}
