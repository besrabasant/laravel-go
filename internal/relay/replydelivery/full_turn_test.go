// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import (
	"errors"
	"fmt"
	"testing"
)

// TestFullTurnRunsInConfiguredDirectory checks that full mode with every
// gate passing runs one full turn there and journals it as full.
func TestFullTurnRunsInConfiguredDirectory(t *testing.T) {
	harness := newDeliveryHarness()
	full := harness.enableFull()
	deliverOnce(t, harness)
	if len(full.turns) != 1 || full.turns[0].Directory != "/work/project" || harness.launcher.launches != 0 {
		t.Fatalf("full turns %+v, relay-only launches %d", full.turns, harness.launcher.launches)
	}
	record := harness.journal.records[0]
	if record.ReplyMode != ReplyModeFull || record.FullFallback != FullFallbackNone || record.Outcome != OutcomeAcknowledged {
		t.Fatalf("record = %+v", record)
	}
}

// TestFullTurnGatesFallBackToRelayOnly checks every gate's reason and that
// the relay-only turn then runs.
func TestFullTurnGatesFallBackToRelayOnly(t *testing.T) {
	cases := map[FullFallbackReason]func(*deliveryHarness){
		FullFallbackPeerNotAllowed: func(h *deliveryHarness) {
			h.background = fakeBackgroundPolicies{policy: BackgroundPolicy{Mode: BackgroundModeFull, FullPeers: PeerAllowlist{99}}}
		},
		FullFallbackSenderUnverified:      func(h *deliveryHarness) { h.senders.proven = false },
		FullFallbackConversationNotDirect: func(h *deliveryHarness) { h.membership.direct = false },
		FullFallbackDirectoryMissing:      func(h *deliveryHarness) { h.background = fakeBackgroundPolicies{err: ErrBackgroundDirectoryMissing} },
		FullFallbackPolicyInvalid:         func(h *deliveryHarness) { h.background = fakeBackgroundPolicies{err: errors.New("bad json")} },
		FullFallbackUnsupported:           func(h *deliveryHarness) { h.full = nil },
	}
	for reason, script := range cases {
		harness := newDeliveryHarness()
		harness.enableFull()
		script(harness)
		deliverOnce(t, harness)
		assertFullFallback(t, harness, reason)
	}
}

// TestFullTurnRateLimitFallsBack spends the hourly budget and checks the
// next message runs relay-only.
func TestFullTurnRateLimitFallsBack(t *testing.T) {
	harness := newDeliveryHarness()
	full := harness.enableFull()
	full.acknowledge = false
	harness.inbox.pending = nil
	for id := 1; id <= MaxFullTurnsPerPeerPerHour+1; id++ {
		harness.inbox.pending = append(harness.inbox.pending, Message{ID: MessageID(id), ConversationID: ConversationID(id), Sender: allowedPeer, Replyable: true})
	}
	deliverOnce(t, harness)
	if len(full.turns) != MaxFullTurnsPerPeerPerHour {
		t.Fatalf("full turns = %d", len(full.turns))
	}
	assertFullFallback(t, harness, FullFallbackRateLimited)
}

// TestFullTurnNotStartedRunsRelayOnlyTurn checks the same-attempt fallback.
func TestFullTurnNotStartedRunsRelayOnlyTurn(t *testing.T) {
	harness := newDeliveryHarness()
	full := harness.enableFull()
	full.acknowledge, full.err = false, fmt.Errorf("%w: exit 2", ErrFullTurnNotStarted)
	deliverOnce(t, harness)
	assertFullFallback(t, harness, FullFallbackNotStarted)
}

// TestRelayOnlyModeKeepsTodaysTurn checks that a relay-only policy is no
// fallback and does not re-read the inbox before the turn.
func TestRelayOnlyModeKeepsTodaysTurn(t *testing.T) {
	harness := newDeliveryHarness()
	harness.background = fakeBackgroundPolicies{policy: DefaultBackgroundPolicy()}
	deliverOnce(t, harness)
	assertFullFallback(t, harness, FullFallbackNone)
	if harness.inbox.listings != 2 {
		t.Fatalf("inbox listed %d times", harness.inbox.listings)
	}
}

// TestFullModeRechecksInboxBeforeTurn acknowledges the message after the
// pass listed it and checks no full turn starts.
func TestFullModeRechecksInboxBeforeTurn(t *testing.T) {
	harness := newDeliveryHarness()
	full := harness.enableFull()
	harness.inbox.beforeListing = func() {
		if harness.inbox.listings > 1 {
			harness.inbox.acknowledge(41)
		}
	}
	deliverOnce(t, harness)
	if len(full.turns) != 0 || harness.journal.records[0].ReplyMode != ReplyModeLive {
		t.Fatalf("full turns %d, record %+v", len(full.turns), harness.journal.records)
	}
}

// TestParseBackgroundModeRejectsUnknownValues checks the wire boundary.
func TestParseBackgroundModeRejectsUnknownValues(t *testing.T) {
	if mode, err := ParseBackgroundMode(""); err != nil || mode != BackgroundModeRelayOnly {
		t.Fatalf("empty mode = %q, %v", mode, err)
	}
	if _, err := ParseBackgroundMode("unrestricted"); err == nil {
		t.Fatal("unknown mode accepted")
	}
	if FullFallbackReason("full_maybe").Valid() || !ReplyModeFull.Valid() {
		t.Fatal("wire validation is wrong")
	}
}

// assertFullFallback checks that a relay-only turn ran with reason.
func assertFullFallback(t *testing.T, harness *deliveryHarness, reason FullFallbackReason) {
	t.Helper()
	records := harness.journal.records
	if harness.launcher.launches == 0 || len(records) == 0 {
		t.Fatalf("%q: no relay-only turn ran", reason)
	}
	if last := records[len(records)-1]; last.FullFallback != reason || last.ReplyMode == ReplyModeFull {
		t.Fatalf("last record %+v, want relay-only with %q", last, reason)
	}
}
