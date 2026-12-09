// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relaydashboard

import (
	"testing"
	"time"
)

func TestSessionOnlineMatchesRelayHeartbeatWindow(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	seen := now.Add(-sessionOnlineWindow + time.Second)
	if !sessionOnline(&seen, now) {
		t.Fatal("recent heartbeat should be online")
	}
	seen = now.Add(-sessionOnlineWindow)
	if sessionOnline(&seen, now) {
		t.Fatal("heartbeat at the expiry boundary should be offline")
	}
	if sessionOnline(nil, now) {
		t.Fatal("session without a heartbeat should be offline")
	}
}
