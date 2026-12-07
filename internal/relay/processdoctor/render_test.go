// SPDX-License-Identifier: MIT
// Version: 1.0.0

package processdoctor

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

// TestWriteReportNamesHoldersWithoutRawIDs prints a stoppable agy holding a
// presence lock and a watcher lock held by a bridge.
func TestWriteReportNamesHoldersWithoutRawIDs(t *testing.T) {
	var output bytes.Buffer
	WriteReport(&output, renderTestReport())
	row := "10 agy 2d2h 0.00s gone user manager (1166) yes yes conv-1"
	if !strings.Contains(strings.Join(strings.Fields(output.String()), " "), row) {
		t.Errorf("report lacks row %q:\n%s", row, output.String())
	}
	for _, want := range []string{"sha256:" + string(HashInstallationID("account")), "PID 7 agent-relay relay:agent:proxy"} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("report lacks %q:\n%s", want, output.String())
		}
	}
	if strings.Contains(output.String(), "account ") {
		t.Fatalf("report contains a raw installation ID:\n%s", output.String())
	}
}

// renderTestReport holds a stoppable agy with a presence lock and a bridge
// holding its installation's watcher lock.
func renderTestReport() Report {
	bridge := testSnapshot(7, TerminalNone, ParentProcess, 0)
	bridge.Identity = CommandIdentity{Kind: KindRelayBridge, Installation: HashInstallationID("account")}
	return Report{
		At:       testStart.Add(50 * time.Hour),
		Suspects: []Suspect{{Process: testSnapshot(10, TerminalGone, ParentUserManager, 0), Idle: true, PresenceLocks: []string{"conv-1"}}},
		Attached: []ProcessSnapshot{bridge},
		Locks:    []HeldLock{{Kind: LockRelayWatcher, Name: string(HashInstallationID("account")), Holder: 7}},
	}
}

// TestWriteStopActionsListsSignals prints the escalation taken.
func TestWriteStopActionsListsSignals(t *testing.T) {
	var output bytes.Buffer
	WriteStopActions(&output, []StopAction{{Process: testSnapshot(10, TerminalGone, ParentInit, 0), Sent: stopEscalation, Result: StopExited}})
	if !strings.Contains(output.String(), "PID 10 agy: SIGTERM, SIGHUP, SIGKILL -> exited") {
		t.Fatalf("output = %q", output.String())
	}
}
