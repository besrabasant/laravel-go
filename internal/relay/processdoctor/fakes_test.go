// SPDX-License-Identifier: MIT
// Version: 1.0.0

package processdoctor

import (
	"time"
)

// testStart is the start time shared by fake processes.
var testStart = time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)

// fakeProcessTable returns one scripted sample per call.
type fakeProcessTable struct {
	samples [][]ProcessSnapshot
	calls   int
}

// ProviderProcesses returns the next sample, repeating the last one.
func (table *fakeProcessTable) ProviderProcesses() ([]ProcessSnapshot, error) {
	sample := table.samples[min(table.calls, len(table.samples)-1)]
	table.calls++
	return sample, nil
}

// fakeLockTable returns fixed locks.
type fakeLockTable struct{ locks []HeldLock }

// Locks returns the scripted locks.
func (table fakeLockTable) Locks() ([]HeldLock, error) { return table.locks, nil }

// fakeClock records sleeps instead of waiting.
type fakeClock struct {
	now   time.Time
	slept time.Duration
}

// Now returns the fake instant.
func (clock *fakeClock) Now() time.Time { return clock.now }

// Sleep advances the fake instant.
func (clock *fakeClock) Sleep(duration time.Duration) {
	clock.slept += duration
	clock.now = clock.now.Add(duration)
}

// fakeProcesses simulates processes that exit after a chosen signal. It
// implements both ProcessIdentity and Signaller and never touches the OS.
type fakeProcesses struct {
	exitsOn  map[ProcessID]StopSignal // Signal that ends each process.
	gone     map[ProcessID]bool
	received map[ProcessID][]StopSignal
	err      error
}

// newFakeProcesses starts with every listed process running.
func newFakeProcesses(exitsOn map[ProcessID]StopSignal) *fakeProcesses {
	return &fakeProcesses{exitsOn: exitsOn, gone: map[ProcessID]bool{}, received: map[ProcessID][]StopSignal{}}
}

// Running reports the simulated state.
func (processes *fakeProcesses) Running(pid ProcessID, _ time.Time) (bool, error) {
	return !processes.gone[pid], nil
}

// Signal records the signal and ends the process when it is the fatal one.
func (processes *fakeProcesses) Signal(pid ProcessID, _ time.Time, signal StopSignal) error {
	if processes.err != nil {
		return processes.err
	}
	if processes.gone[pid] {
		return ErrProcessGone
	}
	processes.received[pid] = append(processes.received[pid], signal)
	processes.gone[pid] = signal >= processes.exitsOn[pid]
	return nil
}

// testSnapshot builds a provider process sample.
func testSnapshot(pid ProcessID, terminal TerminalState, parent ParentKind, cpu time.Duration) ProcessSnapshot {
	return ProcessSnapshot{
		PID: pid, Identity: CommandIdentity{Kind: KindAntigravity}, Parent: parent, ParentPID: 1166,
		Terminal: terminal, StartedAt: testStart, CPUTime: cpu,
	}
}
