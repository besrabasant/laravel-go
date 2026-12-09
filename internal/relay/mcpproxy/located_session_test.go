// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"testing"
)

// secondReadLocator is a liveTargetLocator stub that, like the Codex
// locator, names its session only on the second read.
type secondReadLocator struct{ reads *int }

// LocateOwnSession fails the first read and succeeds afterwards.
func (locator secondReadLocator) LocateOwnSession(context.Context) (LiveSessionRegistration, error) {
	*locator.reads++
	if *locator.reads < 2 {
		return LiveSessionRegistration{}, errCodexThreadUnconfirmed
	}
	return LiveSessionRegistration{ID: "found"}, nil
}

// TestASessionIsLocatedOnALaterRead keeps reading the same locator, so a
// Codex thread confirmed on its second read is registered.
func TestASessionIsLocatedOnALaterRead(t *testing.T) {
	reads := 0
	own, err := locateConfirmed(context.Background(), secondReadLocator{reads: &reads}, 3, 0)
	if err != nil || own.ID != "found" || reads != 2 {
		t.Fatalf("own = %+v, err = %v, reads = %d", own, err, reads)
	}
}
