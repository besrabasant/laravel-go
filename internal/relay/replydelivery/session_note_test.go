// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import (
	"testing"
	"time"
)

// TestNoteAfterUnclaimedLiveOffer checks that a background turn after the
// claim window leaves one note with identifiers and classifications.
func TestNoteAfterUnclaimedLiveOffer(t *testing.T) {
	harness := newDeliveryHarness()
	harness.enableLive()
	notes := &fakeSessionNotes{}
	harness.notes = notes
	harness.launcher.acknowledge = true
	deliverOnce(t, harness)
	harness.clock.now = harness.clock.now.Add(DefaultLiveClaimTimeout + time.Second)
	deliverOnce(t, harness)
	if len(notes.notes) != 1 {
		t.Fatalf("notes = %+v", notes.notes)
	}
	note := notes.notes[0]
	if note.MessageID != 41 || note.Sender != allowedPeer || note.LiveFallback != LiveFallbackUnclaimed || note.Outcome != OutcomeAcknowledged {
		t.Fatalf("note = %+v", note)
	}
}

// TestNoNoteWithoutLiveDelivery checks that turns never considered for live
// delivery leave no note.
func TestNoNoteWithoutLiveDelivery(t *testing.T) {
	harness := newDeliveryHarness()
	notes := &fakeSessionNotes{}
	harness.notes = notes
	deliverOnce(t, harness)
	if harness.launcher.launches != 1 || len(notes.notes) != 0 {
		t.Fatalf("launches %d, notes %+v", harness.launcher.launches, notes.notes)
	}
}

// TestNoteWorthySkipsRunsWithoutModelTurn checks the note filter.
func TestNoteWorthySkipsRunsWithoutModelTurn(t *testing.T) {
	skipped := []TurnRecord{
		{LiveFallback: LiveFallbackUnclaimed, Outcome: OutcomeSessionBusy},
		{LiveFallback: LiveFallbackUnclaimed, Outcome: OutcomeBridgeUnavailable},
		{LiveFallback: LiveFallbackUnclaimed, Outcome: OutcomeAcknowledged, ReplyMode: ReplyModeLive},
	}
	for _, record := range skipped {
		if noteWorthy(record) {
			t.Fatalf("note for %+v", record)
		}
	}
}

// TestUnprotectedOfferJournalsItsOutcome checks the journal marks a push to
// a session without approvals.
func TestUnprotectedOfferJournalsItsOutcome(t *testing.T) {
	harness := newDeliveryHarness()
	notifier := harness.enableLive()
	notifier.answer = LiveOfferedUnprotected
	deliverOnce(t, harness)
	assertLastRecord(t, harness, OutcomeLiveOfferedUnprotected, FailureNone)
	if harness.launcher.launches != 0 {
		t.Fatal("background turn ran inside the claim window")
	}
}
