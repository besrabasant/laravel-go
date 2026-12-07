// SPDX-License-Identifier: MIT
// Version: 1.0.0

package processdoctor

import (
	"sort"
	"time"
)

// idleSampleWindow is how long the doctor watches CPU time to decide
// whether a process is idle.
const idleSampleWindow = time.Second

// idleCPUAllowance is the most CPU time an idle process may use during the
// sample window: one Linux scheduler tick.
const idleCPUAllowance = 10 * time.Millisecond

// Suspect is a provider process that lost its terminal or its parent.
type Suspect struct {
	Process ProcessSnapshot
	// Idle is true when the process used no more than [idleCPUAllowance]
	// during the sample window.
	Idle bool
	// PresenceLocks are the Antigravity conversations whose presence lock
	// the process holds.
	PresenceLocks []string
}

// Stoppable reports whether --stop-orphans may stop the process: its
// terminal is gone and it is idle. A process that was only reparented,
// such as a provider's background server, is reported but never stopped.
func (suspect Suspect) Stoppable() bool {
	return suspect.Process.Terminal == TerminalGone && suspect.Idle
}

// Report is the result of one diagnosis.
type Report struct {
	At       time.Time
	Suspects []Suspect         // Ordered by PID.
	Attached []ProcessSnapshot // Processes with their terminal and parent.
	Locks    []HeldLock
}

// ProcessDoctor diagnoses and optionally stops detached provider processes.
type ProcessDoctor struct {
	ports DoctorPorts
}

// NewProcessDoctor returns a doctor over the given adapters.
//
// Example:
//
//	doctor := processdoctor.NewProcessDoctor(ports)
//	report, err := doctor.Diagnose()
//	processdoctor.WriteReport(os.Stdout, report)
func NewProcessDoctor(ports DoctorPorts) ProcessDoctor {
	return ProcessDoctor{ports: ports}
}

// Diagnose samples the process table twice, [idleSampleWindow] apart, and
// returns the detached processes with the locks they hold. It never
// signals a process.
func (doctor ProcessDoctor) Diagnose() (Report, error) {
	first, err := doctor.ports.Processes.ProviderProcesses()
	if err != nil {
		return Report{}, err
	}
	doctor.ports.Clock.Sleep(idleSampleWindow)
	second, err := doctor.ports.Processes.ProviderProcesses()
	if err != nil {
		return Report{}, err
	}
	locks, err := doctor.ports.Locks.Locks()
	if err != nil {
		return Report{}, err
	}
	return buildReport(doctor.ports.Clock.Now(), first, second, locks), nil
}

// buildReport classifies the second sample, using the first for idleness.
func buildReport(at time.Time, first, second []ProcessSnapshot, locks []HeldLock) Report {
	earlier := snapshotsByPID(first)
	report := Report{At: at, Locks: locks}
	for _, snapshot := range second {
		if !snapshot.Detached() {
			report.Attached = append(report.Attached, snapshot)
			continue
		}
		report.Suspects = append(report.Suspects, newSuspect(snapshot, earlier, locks))
	}
	sort.Slice(report.Suspects, func(i, j int) bool { return report.Suspects[i].Process.PID < report.Suspects[j].Process.PID })
	sort.Slice(report.Locks, func(i, j int) bool { return lockOrder(report.Locks[i], report.Locks[j]) })
	return report
}

// newSuspect attaches idleness and held presence locks to a snapshot.
func newSuspect(snapshot ProcessSnapshot, earlier map[ProcessID]ProcessSnapshot, locks []HeldLock) Suspect {
	return Suspect{
		Process:       snapshot,
		Idle:          idleSince(earlier[snapshot.PID], snapshot),
		PresenceLocks: presenceLocksHeldBy(snapshot.PID, locks),
	}
}

// idleSince compares two samples of the same process; a process missing
// from the first sample, or with another start time, is not called idle.
func idleSince(before, after ProcessSnapshot) bool {
	if before.PID != after.PID || !before.StartedAt.Equal(after.StartedAt) {
		return false
	}
	return after.CPUTime-before.CPUTime <= idleCPUAllowance
}

// presenceLocksHeldBy lists the Antigravity conversations pid holds open.
func presenceLocksHeldBy(pid ProcessID, locks []HeldLock) []string {
	var names []string
	for _, lock := range locks {
		if lock.Kind == LockAntigravityPresence && lock.Holder == pid {
			names = append(names, lock.Name)
		}
	}
	return names
}

// lockOrder sorts locks by kind, then name, for stable output.
func lockOrder(left, right HeldLock) bool {
	if left.Kind != right.Kind {
		return left.Kind < right.Kind
	}
	return left.Name < right.Name
}

// snapshotsByPID indexes a sample.
func snapshotsByPID(snapshots []ProcessSnapshot) map[ProcessID]ProcessSnapshot {
	indexed := make(map[ProcessID]ProcessSnapshot, len(snapshots))
	for _, snapshot := range snapshots {
		indexed[snapshot.PID] = snapshot
	}
	return indexed
}
