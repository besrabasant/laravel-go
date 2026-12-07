// SPDX-License-Identifier: MIT
// Version: 1.0.0

package processdoctor

import (
	"fmt"
	"io"
	"text/tabwriter"
	"time"
)

// WriteReport prints the diagnosis: detached processes, then watcher and
// presence locks with their holders.
func WriteReport(output io.Writer, report Report) {
	writeSuspects(output, report)
	fmt.Fprintf(output, "%d other provider process(es) have their terminal and parent.\n\n", len(report.Attached))
	writeLocks(output, report, LockRelayWatcher, "Agent Relay watcher locks", "INSTALLATION")
	writeLocks(output, report, LockAntigravityPresence, "Antigravity presence locks held", "CONVERSATION")
}

// writeSuspects prints one row per detached process.
func writeSuspects(output io.Writer, report Report) {
	fmt.Fprintln(output, "Detached provider processes (terminal gone or reparented)")
	table := tabwriter.NewWriter(output, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "PID\tPROGRAM\tAGE\tCPU\tTERMINAL\tPARENT\tIDLE\tSTOPPABLE\tPRESENCE LOCKS")
	for _, suspect := range report.Suspects {
		fmt.Fprintln(table, suspectRow(suspect, report.At))
	}
	table.Flush()
	if len(report.Suspects) == 0 {
		fmt.Fprintln(output, "(none)")
	}
}

// suspectRow formats one detached process.
func suspectRow(suspect Suspect, at time.Time) string {
	process := suspect.Process
	parent := fmt.Sprintf("%s (%d)", process.Parent, process.ParentPID)
	return fmt.Sprintf("%d\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s", process.PID, process.Identity.Label(),
		formatAge(at.Sub(process.StartedAt)), formatCPU(process.CPUTime), process.Terminal, parent,
		yesNo(suspect.Idle), yesNo(suspect.Stoppable()), listOrDash(suspect.PresenceLocks))
}

// writeLocks prints the locks of one kind with their holders.
func writeLocks(output io.Writer, report Report, kind LockKind, title, nameColumn string) {
	fmt.Fprintln(output, title)
	table := tabwriter.NewWriter(output, 0, 0, 2, ' ', 0)
	fmt.Fprintf(table, "%s\tHOLDER\n", nameColumn)
	rows := 0
	for _, lock := range report.Locks {
		if lock.Kind == kind {
			fmt.Fprintf(table, "%s\t%s\n", lockName(lock), holderLabel(lock, report))
			rows++
		}
	}
	table.Flush()
	if rows == 0 {
		fmt.Fprintln(output, "(none)")
	}
	fmt.Fprintln(output)
}

// lockName prefixes installation hashes so they are not read as raw IDs.
func lockName(lock HeldLock) string {
	if lock.Kind == LockRelayWatcher {
		return "sha256:" + lock.Name
	}
	return lock.Name
}

// holderLabel names the holding process when the doctor knows it.
func holderLabel(lock HeldLock, report Report) string {
	if !lock.Held() {
		return "free"
	}
	for _, process := range reportProcesses(report) {
		if process.PID == lock.Holder {
			return fmt.Sprintf("PID %d %s", lock.Holder, process.Identity.Label())
		}
	}
	return fmt.Sprintf("PID %d", lock.Holder)
}

// reportProcesses lists every process in the report.
func reportProcesses(report Report) []ProcessSnapshot {
	processes := append([]ProcessSnapshot(nil), report.Attached...)
	for _, suspect := range report.Suspects {
		processes = append(processes, suspect.Process)
	}
	return processes
}
