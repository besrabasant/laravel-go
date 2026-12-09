// SPDX-License-Identifier: MIT
// Version: 1.0.0

package enrollclient

import (
	"slices"
	"testing"
)

// TestLiveSessionPeersReadsBothForms reads inline and separate values and
// skips other options.
func TestLiveSessionPeersReadsBothForms(t *testing.T) {
	arguments := []string{"relay:agent:proxy", "--client", "codex", "--live-session-peer", "2", "--live-session-peer=3", "--live-session-claim-timeout=5m"}
	if got := LiveSessionPeers(arguments); !slices.Equal(got, []int64{2, 3}) {
		t.Fatalf("peers = %v", got)
	}
}
