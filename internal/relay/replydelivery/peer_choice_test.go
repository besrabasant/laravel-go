// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import (
	"testing"
	"time"
)

// TestSenderNotNamedAtRegistrationGetsFreshTurn covers another peer and a
// message whose sender the inbox did not report.
func TestSenderNotNamedAtRegistrationGetsFreshTurn(t *testing.T) {
	for _, sender := range []PeerID{13, 0} {
		harness := newDeliveryHarness()
		harness.inbox.pending[0].Sender = sender
		forker := harness.enableWorkingSessions(fakeWorkingSessions{session: registeredWorkingSession})
		deliverOnce(t, harness)
		assertFreshFallback(t, harness, FallbackPeerNotAllowed)
		if len(forker.forks) != 0 {
			t.Fatalf("sender %d: a fork answered a peer the user did not name", sender)
		}
	}
}

// TestForkRequiresDirectConversationWithSender gives a fresh turn when the
// local roster is a larger group or cannot be read, and forks for a direct
// conversation with the sender.
func TestForkRequiresDirectConversationWithSender(t *testing.T) {
	for _, membership := range []*fakeMembership{{direct: false}, {direct: true, err: errRosterUnreadable}} {
		harness := newDeliveryHarness()
		forker := harness.enableWorkingSessions(fakeWorkingSessions{session: registeredWorkingSession})
		harness.membership = membership
		deliverOnce(t, harness)
		assertFreshFallback(t, harness, FallbackConversationNotDirect)
		if len(forker.forks) != 0 || len(membership.checks) != 1 || membership.checks[0] != allowedPeer {
			t.Fatalf("membership %+v: forks %d", membership, len(forker.forks))
		}
	}
}

// TestMissingMembershipPortNeverForks fails closed when no roster is wired.
func TestMissingMembershipPortNeverForks(t *testing.T) {
	harness := newDeliveryHarness()
	harness.enableWorkingSessions(fakeWorkingSessions{session: registeredWorkingSession})
	harness.membership = nil
	deliverOnce(t, harness)
	assertFreshFallback(t, harness, FallbackConversationNotDirect)
}

// TestForkedTurnsAreRateLimitedPerPeer lets one peer fork ten times per
// hour, gives the eleventh message a fresh turn, and forks again once the
// window has passed.
func TestForkedTurnsAreRateLimitedPerPeer(t *testing.T) {
	harness := newDeliveryHarness()
	harness.inbox.pending = messagesFrom(allowedPeer, MaxForkedTurnsPerPeerPerHour+1)
	forker := harness.enableWorkingSessions(fakeWorkingSessions{session: registeredWorkingSession})
	forker.acknowledge, harness.launcher.acknowledge = true, true
	delivery := newTestDelivery(t, harness)
	deliverPending(t, delivery)
	assertFreshFallback(t, harness, FallbackRateLimited)
	harness.clock.now = harness.clock.now.Add(time.Hour)
	harness.inbox.pending = messagesFrom(allowedPeer, 1)
	deliverPending(t, delivery)
	assertTurnMode(t, harness, ReplyModeForked, FallbackNone)
	if len(forker.forks) != MaxForkedTurnsPerPeerPerHour+1 {
		t.Fatalf("forks = %d, want %d", len(forker.forks), MaxForkedTurnsPerPeerPerHour+1)
	}
}

// TestParsePeerIDAcceptsOnlyPositiveAgentIDs rejects names and non-positive IDs.
func TestParsePeerIDAcceptsOnlyPositiveAgentIDs(t *testing.T) {
	if peer, err := ParsePeerID("12"); err != nil || peer != 12 {
		t.Fatalf("ParsePeerID(12) = %d, %v", peer, err)
	}
	for _, raw := range []string{"", "0", "-4", "codex", "12a", "1.5"} {
		if _, err := ParsePeerID(raw); err == nil {
			t.Errorf("peer %q accepted", raw)
		}
	}
}

// messagesFrom returns count replyable messages from one sender with IDs
// from 100 upwards.
func messagesFrom(sender PeerID, count int) []Message {
	messages := make([]Message, count)
	for index := range messages {
		messages[index] = Message{ID: MessageID(100 + index), ConversationID: 9, Sender: sender, Replyable: true}
	}
	return messages
}

// newTestDelivery builds a core over the harness, kept across calls so its
// in-memory fork budget persists.
func newTestDelivery(t *testing.T, harness *deliveryHarness) *ReplyDelivery {
	t.Helper()
	delivery, err := NewReplyDelivery(harness.ports())
	if err != nil {
		t.Fatal(err)
	}
	return delivery
}

// deliverPending runs one delivery pass and fails the test on an error.
func deliverPending(t *testing.T, delivery *ReplyDelivery) {
	t.Helper()
	if err := delivery.DeliverPending(t.Context()); err != nil {
		t.Fatal(err)
	}
}
