// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import (
	"errors"
	"testing"
	"time"
)

// TestLiveOfferAcknowledgedBySessionRunsNoBackgroundTurn offers the message,
// lets the open session acknowledge it, and checks no turn ever starts.
func TestLiveOfferAcknowledgedBySessionRunsNoBackgroundTurn(t *testing.T) {
	harness := newDeliveryHarness()
	notifier := harness.enableLive()
	notifier.acknowledge = true
	deliverOnce(t, harness)
	harness.clock.now = harness.clock.now.Add(DefaultLiveClaimTimeout + time.Second)
	deliverOnce(t, harness)
	if harness.launcher.launches != 0 || len(notifier.offers) != 1 {
		t.Fatalf("launches %d, offers %d", harness.launcher.launches, len(notifier.offers))
	}
	if body := notifier.offers[0].Body; body != "status?" {
		t.Fatalf("offered body = %q", body)
	}
	assertLastRecord(t, harness, OutcomeLiveOffered, FailureNone)
}

// TestUnclaimedLiveOfferFallsBackAfterDeadline holds the background turn
// for the claim window, then runs it once with live_unclaimed.
func TestUnclaimedLiveOfferFallsBackAfterDeadline(t *testing.T) {
	harness := newDeliveryHarness()
	notifier := harness.enableLive()
	deliverOnce(t, harness)
	harness.clock.now = harness.clock.now.Add(DefaultLiveClaimTimeout - time.Second)
	deliverOnce(t, harness)
	if harness.launcher.launches != 0 {
		t.Fatal("a background turn started inside the claim window")
	}
	harness.clock.now = harness.clock.now.Add(2 * time.Second)
	deliverOnce(t, harness)
	assertLiveFallback(t, harness, LiveFallbackUnclaimed)
	if len(notifier.offers) != 1 {
		t.Fatalf("message offered %d times", len(notifier.offers))
	}
}

// TestSessionAcknowledgementJustBeforeFallbackWins acknowledges the message
// after the pass listed it but before the fallback turn would start.
func TestSessionAcknowledgementJustBeforeFallbackWins(t *testing.T) {
	harness := newDeliveryHarness()
	harness.enableLive()
	deliverOnce(t, harness)
	harness.clock.now = harness.clock.now.Add(DefaultLiveClaimTimeout + time.Second)
	harness.inbox.beforeListing = func() {
		if harness.inbox.listings > 1 {
			harness.inbox.acknowledge(41)
		}
	}
	harness.inbox.listings = 0
	deliverOnce(t, harness)
	if harness.launcher.launches != 0 {
		t.Fatal("background turn answered a message the live session acknowledged")
	}
}

// TestDeclinedOrFailedOfferRunsBackgroundTurnImmediately covers a notifier
// with no open session, a notifier error, and an unreadable message.
func TestDeclinedOrFailedOfferRunsBackgroundTurnImmediately(t *testing.T) {
	for reason, script := range map[LiveFallbackReason]func(*deliveryHarness, *fakeLiveNotifier){
		LiveFallbackDeclined: func(_ *deliveryHarness, notifier *fakeLiveNotifier) { notifier.answer = LiveDeclined },
		LiveFallbackFailed:   func(_ *deliveryHarness, notifier *fakeLiveNotifier) { notifier.err = errLiveSocket },
	} {
		harness := newDeliveryHarness()
		script(harness, harness.enableLive())
		deliverOnce(t, harness)
		assertLiveFallback(t, harness, reason)
	}
	harness := newDeliveryHarness()
	harness.enableLive()
	harness.live.Reader = fakeLiveReader{err: errors.New("message no longer listed")}
	deliverOnce(t, harness)
	assertLiveFallback(t, harness, LiveFallbackFailed)
}

// TestLiveGatesSendMessagesToBackgroundTurns refuses unregistered sessions,
// unnamed peers, and conversations that are not direct, without offering.
func TestLiveGatesSendMessagesToBackgroundTurns(t *testing.T) {
	for reason, script := range map[LiveFallbackReason]func(*deliveryHarness){
		LiveFallbackNotRegistered:         func(h *deliveryHarness) { h.live.Sessions = fakeLiveSessions{err: ErrNoLiveSession} },
		LiveFallbackRegistrationInvalid:   func(h *deliveryHarness) { h.live.Sessions = fakeLiveSessions{err: errors.New("bad file")} },
		LiveFallbackPeerNotAllowed:        func(h *deliveryHarness) { h.inbox.pending[0].Sender = 13 },
		LiveFallbackConversationNotDirect: func(h *deliveryHarness) { h.membership.direct = false },
	} {
		harness := newDeliveryHarness()
		notifier := harness.enableLive()
		script(harness)
		deliverOnce(t, harness)
		assertLiveFallback(t, harness, reason)
		if len(notifier.offers) != 0 {
			t.Errorf("%s: message offered despite the gate", reason)
		}
	}
}

// TestLiveOffersAreRateLimitedPerPeer offers ten messages from one peer in
// an hour and sends the eleventh to a background turn.
func TestLiveOffersAreRateLimitedPerPeer(t *testing.T) {
	harness := newDeliveryHarness()
	harness.inbox.pending = messagesFrom(allowedPeer, MaxLiveOffersPerPeerPerHour+1)
	notifier := harness.enableLive()
	deliverPending(t, newTestDelivery(t, harness))
	if len(notifier.offers) != MaxLiveOffersPerPeerPerHour || harness.launcher.launches != 1 {
		t.Fatalf("offers %d, launches %d", len(notifier.offers), harness.launcher.launches)
	}
	assertLiveFallback(t, harness, LiveFallbackRateLimited)
}

// TestDeclinedMessageIsNotOfferedAgainOnRetry keeps the first decision for
// later passes, including a restart that reloads the saved state.
func TestDeclinedMessageIsNotOfferedAgainOnRetry(t *testing.T) {
	harness := newDeliveryHarness()
	notifier := harness.enableLive()
	notifier.answer = LiveDeclined
	deliverOnce(t, harness)
	harness.clock.now = harness.state.schedule[41].NextAttempt.Add(time.Second)
	notifier.answer = LiveOffered
	deliverOnce(t, harness)
	if len(notifier.offers) != 1 || harness.launcher.launches != 2 {
		t.Fatalf("offers %d, launches %d", len(notifier.offers), harness.launcher.launches)
	}
	assertLiveFallback(t, harness, LiveFallbackDeclined)
}

// TestLiveDisabledKeepsTodaysBehaviour starts the background turn at once
// and journals no live reason.
func TestLiveDisabledKeepsTodaysBehaviour(t *testing.T) {
	harness := newDeliveryHarness()
	deliverOnce(t, harness)
	assertLiveFallback(t, harness, LiveFallbackNone)
	if harness.inbox.listings != 2 {
		t.Fatalf("inbox listed %d times; live re-check ran while disabled", harness.inbox.listings)
	}
}

// assertLiveFallback checks that a background turn ran and journaled reason.
func assertLiveFallback(t *testing.T, harness *deliveryHarness, reason LiveFallbackReason) {
	t.Helper()
	if harness.launcher.launches == 0 || len(harness.journal.records) == 0 {
		t.Fatalf("%s: no background turn ran", reason)
	}
	if got := harness.journal.records[len(harness.journal.records)-1].LiveFallback; got != reason {
		t.Fatalf("live fallback = %q, want %q", got, reason)
	}
}
