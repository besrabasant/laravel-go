// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"testing"

	"app/internal/relay/mcpproxy"
)

// TestRetriesOfOneMessagePrintOnce prints the first failed attempt and the
// answer, but not repeated failures of the same message.
func TestRetriesOfOneMessagePrintOnce(t *testing.T) {
	filter := newRetryFilter()
	failed := mcpproxy.DeliveryRecord{MessageID: 7}
	answered := mcpproxy.DeliveryRecord{MessageID: 7, Acknowledged: true}
	got := []bool{filter.show(failed), filter.show(failed), filter.show(mcpproxy.DeliveryRecord{MessageID: 8}), filter.show(answered)}
	if want := []bool{true, false, true, true}; !equalBools(got, want) {
		t.Fatalf("shown = %v, want %v", got, want)
	}
}

// equalBools compares two bool slices.
func equalBools(left, right []bool) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}
