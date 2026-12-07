// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

// TestBridgeStartFailureRetriesSoonWithoutModelTurn keeps unreachable relays
// from spending a model turn or a backoff step.
func TestBridgeStartFailureRetriesSoonWithoutModelTurn(t *testing.T) {
	harness := newDeliveryHarness()
	harness.reachability.err = errors.New("bridge exited before initialize")
	deliverOnce(t, harness)
	if harness.launcher.launches != 0 {
		t.Fatal("a model turn started although the relay was unreachable")
	}
	assertLastRecord(t, harness, OutcomeBridgeUnavailable, FailureBridgeStart)
	if harness.journal.records[0].BridgeError == "" {
		t.Fatal("bridge start error was not journaled")
	}
	assertNextAttempt(t, harness, RetryDelay, 0)
}

// TestUnacknowledgedTurnsBackOffThenPark checks the 1, 5, 15, 60 minute steps
// and the 24-hour park that follows them.
func TestUnacknowledgedTurnsBackOffThenPark(t *testing.T) {
	harness := newDeliveryHarness()
	steps := []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour, ParkDuration, ParkDuration}
	for turn, step := range steps {
		deliverOnce(t, harness)
		assertLastRecord(t, harness, OutcomeNotAcknowledged, FailureNone)
		assertNextAttempt(t, harness, step, turn+1)
		harness.clock.now = harness.state.schedule[41].NextAttempt.Add(time.Second)
	}
}

// TestAcknowledgedTurnClearsState removes the retry entry once handled.
func TestAcknowledgedTurnClearsState(t *testing.T) {
	harness := newDeliveryHarness()
	harness.launcher.acknowledge = true
	harness.state.schedule = DeliverySchedule{41: {UnacknowledgedTurns: 2}}
	deliverOnce(t, harness)
	assertLastRecord(t, harness, OutcomeAcknowledged, FailureNone)
	if _, kept := harness.state.schedule[41]; kept || !harness.journal.records[0].Acknowledged() {
		t.Fatalf("acknowledged message state = %v", harness.state.schedule)
	}
}

// TestProviderFailureRecordsExitCodeAndRetriesSoon keeps CLI failures cheap.
func TestProviderFailureRecordsExitCodeAndRetriesSoon(t *testing.T) {
	harness := newDeliveryHarness()
	harness.launcher.err = fmt.Errorf("run codex: %w", fakeExitError{code: 2})
	deliverOnce(t, harness)
	assertLastRecord(t, harness, OutcomeProviderFailed, FailureProviderExit)
	if code := harness.journal.records[0].ExitCode; code == nil || *code != 2 {
		t.Fatalf("exit code = %v", code)
	}
	assertNextAttempt(t, harness, RetryDelay, 0)
}

// TestTimedOutTurnRetriesSoon distinguishes the time limit from other failures.
func TestTimedOutTurnRetriesSoon(t *testing.T) {
	harness := newDeliveryHarness()
	harness.launcher.err = fmt.Errorf("claude turn: %w", ErrTurnTimedOut)
	deliverOnce(t, harness)
	assertLastRecord(t, harness, OutcomeTimedOut, FailureTimeLimit)
	assertNextAttempt(t, harness, RetryDelay, 0)
}

// TestScheduledAndLifecycleMessagesDoNotStartTurns respects backoff and
// never wakes a model for MLS lifecycle items.
func TestScheduledAndLifecycleMessagesDoNotStartTurns(t *testing.T) {
	harness := newDeliveryHarness()
	harness.inbox.pending = append(harness.inbox.pending, Message{ID: 42, ConversationID: 9})
	harness.state.schedule = DeliverySchedule{41: {NextAttempt: harness.clock.now.Add(time.Minute)}}
	deliverOnce(t, harness)
	if harness.launcher.launches != 0 || harness.reachability.checks != 0 {
		t.Fatalf("turns started = %d, checks = %d", harness.launcher.launches, harness.reachability.checks)
	}
}

// fakeExitError mimics *exec.ExitError's ExitCode method.
type fakeExitError struct{ code int }

// Error describes the fake exit.
func (err fakeExitError) Error() string { return fmt.Sprintf("exit status %d", err.code) }

// ExitCode returns the scripted exit status.
func (err fakeExitError) ExitCode() int { return err.code }

// deliverOnce builds a core from the harness state and runs one pass.
func deliverOnce(t *testing.T, harness *deliveryHarness) {
	t.Helper()
	delivery, err := NewReplyDelivery(harness.ports())
	if err != nil {
		t.Fatal(err)
	}
	if err := delivery.DeliverPending(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// assertLastRecord checks the outcome and failure class of the most recent
// journaled turn.
func assertLastRecord(t *testing.T, harness *deliveryHarness, outcome Outcome, class FailureClass) {
	t.Helper()
	records := harness.journal.records
	if len(records) == 0 || records[len(records)-1].Outcome != outcome || records[len(records)-1].FailureClass != class {
		t.Fatalf("journaled turns = %+v, want last %q/%q", records, outcome, class)
	}
}

// assertNextAttempt checks message 41's saved deadline and backoff counter.
func assertNextAttempt(t *testing.T, harness *deliveryHarness, delay time.Duration, turns int) {
	t.Helper()
	record := harness.state.schedule[41]
	if !record.NextAttempt.Equal(harness.clock.now.Add(delay)) || record.UnacknowledgedTurns != turns {
		t.Fatalf("schedule = %+v, want +%s after %d unacknowledged turns", record, delay, turns)
	}
}
