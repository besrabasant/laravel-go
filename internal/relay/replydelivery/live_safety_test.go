// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import (
	"fmt"
	"testing"
	"time"
)

// TestUnprovenSenderNeverForksOrPushes sends a message whose MLS signature
// does not prove the relay's sender, or with no proof port at all, to a
// fresh turn without a fork or a live offer.
func TestUnprovenSenderNeverForksOrPushes(t *testing.T) {
	for _, senders := range []*fakeSenders{{proven: false}, nil} {
		harness := newDeliveryHarness()
		forker := harness.enableWorkingSessions(fakeWorkingSessions{session: registeredWorkingSession})
		notifier := harness.enableLive()
		harness.senders = senders
		deliverOnce(t, harness)
		assertFreshFallback(t, harness, FallbackSenderUnverified)
		assertLiveFallback(t, harness, LiveFallbackSenderUnverified)
		if len(forker.forks) != 0 || len(notifier.offers) != 0 {
			t.Fatalf("senders %+v: forks %d, offers %d", senders, len(forker.forks), len(notifier.offers))
		}
	}
}

// TestPreviouslyScheduledMessageIsNeverPushed records a declined decision for
// a message that already had a background turn, instead of pushing a stale
// or parked message into the open session.
func TestPreviouslyScheduledMessageIsNeverPushed(t *testing.T) {
	harness := newDeliveryHarness()
	notifier := harness.enableLive()
	harness.state.schedule = DeliverySchedule{41: {NextAttempt: harness.clock.now.Add(-time.Minute), UnacknowledgedTurns: 3}}
	deliverOnce(t, harness)
	if len(notifier.offers) != 0 {
		t.Fatal("a parked message was pushed into the open session")
	}
	assertLiveFallback(t, harness, LiveFallbackPreviouslyParked)
}

// TestOfferThatMayHaveArrivedKeepsTheClaimWindow treats an error after the
// offer may have been written as offered, so no background turn races it.
func TestOfferThatMayHaveArrivedKeepsTheClaimWindow(t *testing.T) {
	harness := newDeliveryHarness()
	harness.enableLive().err = errLiveReplyLost
	deliverOnce(t, harness)
	if harness.launcher.launches != 0 || harness.state.schedule[41].LiveClaimDeadline.IsZero() {
		t.Fatal("an offer with an unknown outcome started a background turn at once")
	}
}

// TestOfferThatCannotReachASessionRunsTheTurnNow covers an unusable channel
// and a desktop-only notification: nothing can claim the message.
func TestOfferThatCannotReachASessionRunsTheTurnNow(t *testing.T) {
	for reason, script := range map[LiveFallbackReason]func(*fakeLiveNotifier){
		LiveFallbackUnavailable: func(n *fakeLiveNotifier) {
			n.err = fmt.Errorf("claude bridge never initialized: %w", ErrLiveSessionUnavailable)
		},
		LiveFallbackNotifiedOnly: func(n *fakeLiveNotifier) { n.answer = LiveNotifiedOnly },
	} {
		harness := newDeliveryHarness()
		script(harness.enableLive())
		deliverOnce(t, harness)
		assertLiveFallback(t, harness, reason)
	}
}

// TestLiveDecisionsAlwaysCarryARetryDeadline keeps every saved record
// loadable by versions that reject a zero next_attempt.
func TestLiveDecisionsAlwaysCarryARetryDeadline(t *testing.T) {
	for _, answer := range []LiveOffer{LiveOffered, LiveDeclined} {
		harness := newDeliveryHarness()
		harness.enableLive().answer = answer
		deliverOnce(t, harness)
		if record, saved := harness.state.schedule[41]; saved && record.NextAttempt.IsZero() {
			t.Fatalf("answer %d saved a record without next_attempt", answer)
		}
	}
}
