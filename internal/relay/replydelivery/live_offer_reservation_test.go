// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import (
	"errors"
	"testing"
	"time"
)

// errStateDiskFull is a scripted retry-state save failure.
var errStateDiskFull = errors.New("no space left on device")

// TestOfferIsSavedBeforeTheSessionSeesIt checks that the claim window is
// already persisted when the notifier runs.
func TestOfferIsSavedBeforeTheSessionSeesIt(t *testing.T) {
	harness := newDeliveryHarness()
	notifier := harness.enableLive()
	var saved time.Time
	notifier.onOffer = func() { saved = harness.state.schedule[41].LiveClaimDeadline }
	deliverOnce(t, harness)
	if saved.IsZero() {
		t.Fatal("the offer was made before its claim window was saved")
	}
}

// TestUnsavedOfferIsNeverMade falls back to the background turn when the
// claim window cannot be saved, instead of making an offer a restart could
// repeat.
func TestUnsavedOfferIsNeverMade(t *testing.T) {
	harness := newDeliveryHarness()
	notifier := harness.enableLive()
	harness.state.failNextSave = true
	deliverOnce(t, harness)
	if len(notifier.offers) != 0 {
		t.Fatal("an offer was made without a saved claim window")
	}
	assertLiveFallback(t, harness, LiveFallbackStateUnsaved)
}

// TestRestartDuringAnOfferHoldsThenFallsBack restarts with only the saved
// claim window: the message is held until the deadline, then answered by a
// background turn, and never offered again.
func TestRestartDuringAnOfferHoldsThenFallsBack(t *testing.T) {
	harness := newDeliveryHarness()
	notifier := harness.enableLive()
	now := harness.clock.now
	harness.state.schedule = DeliverySchedule{41: {NextAttempt: now, LiveClaimDeadline: now.Add(time.Minute)}}
	deliverOnce(t, harness)
	if len(notifier.offers) != 0 || harness.launcher.launches != 0 {
		t.Fatalf("before the deadline: offers %d, launches %d", len(notifier.offers), harness.launcher.launches)
	}
	harness.clock.now = now.Add(2 * time.Minute)
	deliverOnce(t, harness)
	if len(notifier.offers) != 0 {
		t.Fatal("the message was offered again after a restart")
	}
	assertLiveFallback(t, harness, LiveFallbackUnclaimed)
}
