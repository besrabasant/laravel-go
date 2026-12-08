// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import "testing"

// TestHeldConversationLockSkipsWithoutBackoff checks that a held lock runs
// no turn, saves no reservation, and leaves the message due.
func TestHeldConversationLockSkipsWithoutBackoff(t *testing.T) {
	for _, locks := range []*fakeConversationLocks{{held: true}, {err: errLockUnusable}} {
		harness := newDeliveryHarness()
		harness.locks = locks
		deliverOnce(t, harness)
		if harness.launcher.launches != 0 || len(harness.journal.records) != 0 {
			t.Fatalf("turn ran under a held lock: %+v", harness.journal.records)
		}
		if _, scheduled := harness.state.schedule[41]; scheduled {
			t.Fatalf("a backoff slot was spent: %+v", harness.state.schedule)
		}
	}
}

// TestConversationLockReleasedAfterTurn checks the lease is released once.
func TestConversationLockReleasedAfterTurn(t *testing.T) {
	harness := newDeliveryHarness()
	locks := &fakeConversationLocks{}
	harness.locks = locks
	deliverOnce(t, harness)
	if harness.launcher.launches != 1 || locks.releases != 1 {
		t.Fatalf("launches %d, releases %d", harness.launcher.launches, locks.releases)
	}
}
