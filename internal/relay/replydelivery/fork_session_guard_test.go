// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import "testing"

// TestBusyConversationThreadDelaysForkWithoutSpendingBudget applies the
// session guard to forked turns too: a fork that never starts falls back to
// a fresh turn that resumes the conversation's thread, so a busy thread ends
// the attempt before the fork is chosen, the roster is read, or the
// sender's fork budget is used.
func TestBusyConversationThreadDelaysForkWithoutSpendingBudget(t *testing.T) {
	harness := newDeliveryHarness()
	forker := harness.enableWorkingSessions(fakeWorkingSessions{session: registeredWorkingSession})
	harness.sessions.open = true
	deliverOnce(t, harness)
	if len(forker.forks) != 0 || harness.launcher.launches != 0 || len(harness.membership.checks) != 0 {
		t.Fatalf("forks = %d, launches = %d, roster checks = %d", len(forker.forks), harness.launcher.launches, len(harness.membership.checks))
	}
	assertLastRecord(t, harness, OutcomeSessionBusy, FailureSessionOpenElsewhere)
}
