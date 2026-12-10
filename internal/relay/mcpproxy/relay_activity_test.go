// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"path/filepath"
	"testing"
	"time"
)

func TestTheHeartbeatWaitsOutRecentRelayCalls(t *testing.T) {
	clock, now := &relayActivityClock{}, time.Unix(1000, 0)
	if !clock.heartbeatDue(now, time.Minute) || clock.heartbeatWait(now, time.Minute) != time.Minute {
		t.Fatal("a bridge that never called the relay must heartbeat each interval")
	}
	clock.record(now.Add(-20 * time.Second))
	if clock.heartbeatDue(now, time.Minute) || clock.heartbeatWait(now, time.Minute) != 40*time.Second {
		t.Fatalf("after a call 20 s ago: due = %v, wait = %v; want false and 40 s", clock.heartbeatDue(now, time.Minute), clock.heartbeatWait(now, time.Minute))
	}
	clock.record(now)
	if wait := clock.heartbeatWait(now, time.Minute); wait != time.Minute {
		t.Fatalf("wait right after a call = %v, want a full interval", wait)
	}
}

func TestOneBridgeHoldsTheInstallationLease(t *testing.T) {
	path := filepath.Join(t.TempDir(), "installation.maintenance.lock")
	first, second := newInstallationLease(path), newInstallationLease(path)
	if !first.Holds() || second.Holds() {
		t.Fatal("both bridges or neither held the lease")
	}
	if !first.Holds() {
		t.Fatal("the holder lost the lease on its next check")
	}
	first.Release()
	if !second.Holds() {
		t.Fatal("the lease was not taken over after its holder released it")
	}
}

func TestAMissingLeaseAlwaysHolds(t *testing.T) {
	var lease *installationLease
	if !lease.Holds() {
		t.Fatal("a bridge without a lease file must keep its own maintenance")
	}
	lease.Release()
}
