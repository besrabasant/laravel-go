// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import (
	"context"
	"errors"
	"testing"
)

// fakeSessionGuard answers with a scripted open state or error and counts
// checks.
type fakeSessionGuard struct {
	open   bool
	err    error
	checks int
}

// SessionOpenElsewhere returns the scripted answer.
func (guard *fakeSessionGuard) SessionOpenElsewhere(context.Context, Message) (bool, error) {
	guard.checks++
	return guard.open, guard.err
}

// TestBusyProviderSessionDelaysWithoutRelayCheckOrModelTurn keeps a thread
// the user has open from getting a second writer, without spending a model
// turn, a KeyPackage, or a backoff step.
func TestBusyProviderSessionDelaysWithoutRelayCheckOrModelTurn(t *testing.T) {
	harness := newDeliveryHarness()
	harness.sessions.open = true
	deliverOnce(t, harness)
	if harness.launcher.launches != 0 || harness.reachability.checks != 0 {
		t.Fatalf("launches = %d, reachability checks = %d", harness.launcher.launches, harness.reachability.checks)
	}
	assertLastRecord(t, harness, OutcomeSessionBusy, FailureSessionOpenElsewhere)
	assertNextAttempt(t, harness, RetryDelay, 0)
}

// TestUnreadableSessionMarkerStillDelivers treats a failed check as free so
// a broken marker cannot stall delivery.
func TestUnreadableSessionMarkerStillDelivers(t *testing.T) {
	harness := newDeliveryHarness()
	harness.sessions.err = errors.New("presence directory unreadable")
	harness.launcher.acknowledge = true
	deliverOnce(t, harness)
	assertLastRecord(t, harness, OutcomeAcknowledged, FailureNone)
}

// TestSessionBusyIsAKnownWireValue lets the journal read busy entries back.
func TestSessionBusyIsAKnownWireValue(t *testing.T) {
	if !OutcomeSessionBusy.Valid() || !FailureSessionOpenElsewhere.Valid() {
		t.Fatal("session busy outcome or class rejected as unknown")
	}
}
