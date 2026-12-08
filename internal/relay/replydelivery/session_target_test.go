// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import "testing"

// TestSessionTargetedMessageNeverStartsABackgroundTurn leaves a message the
// relay routed to this session pending instead of answering it in the
// background, where no session could read it.
func TestSessionTargetedMessageNeverStartsABackgroundTurn(t *testing.T) {
	harness := newDeliveryHarness()
	harness.inbox.pending[0].ForSession = true
	deliverOnce(t, harness)
	if harness.launcher.launches != 0 || len(harness.journal.records) != 0 {
		t.Fatalf("launches = %d, journal = %d", harness.launcher.launches, len(harness.journal.records))
	}
}
