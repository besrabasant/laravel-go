// SPDX-License-Identifier: MIT
// Version: 1.0.0

package enrollclient

import (
	"slices"
	"testing"
)

// TestLiveSessionOptionsAreReplacedNotAppended drops the old options and
// their values, keeps every other argument, and adds the new ones.
func TestLiveSessionOptionsAreReplacedNotAppended(t *testing.T) {
	current := []string{"relay:agent:proxy", "--url", "http://127.0.0.1:8000", "--live-session-delivery", "--live-session-peer", "4", "--live-session-claim-timeout=5m", "--client", "codex"}
	got := append(withoutLiveSessionOptions(current), LiveSessionArguments([]int64{2, 3})...)
	want := []string{"relay:agent:proxy", "--url", "http://127.0.0.1:8000", "--client", "codex", "--live-session-delivery", "--live-session-peer=2", "--live-session-peer=3"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
}
