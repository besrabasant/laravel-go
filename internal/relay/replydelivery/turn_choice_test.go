// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import (
	"errors"
	"fmt"
	"testing"
)

// TestDisabledWorkingSessionsRunFreshTurnsWithoutNotice keeps the default
// behaviour unchanged: no fork and no fallback notice in the prompt.
func TestDisabledWorkingSessionsRunFreshTurnsWithoutNotice(t *testing.T) {
	harness := newDeliveryHarness()
	deliverOnce(t, harness)
	assertTurnMode(t, harness, ReplyModeFresh, FallbackNone)
	if harness.launcher.launches != 1 || harness.launcher.lastTurn.Fallback != FallbackNone {
		t.Fatalf("fresh turn = %+v after %d launches", harness.launcher.lastTurn, harness.launcher.launches)
	}
}

// TestRegisteredWorkingSessionIsForked runs the fork instead of a fresh turn.
func TestRegisteredWorkingSessionIsForked(t *testing.T) {
	harness := newDeliveryHarness()
	forker := harness.enableWorkingSessions(fakeWorkingSessions{session: registeredWorkingSession})
	forker.acknowledge = true
	deliverOnce(t, harness)
	assertTurnMode(t, harness, ReplyModeForked, FallbackNone)
	assertLastRecord(t, harness, OutcomeAcknowledged, FailureNone)
	if len(forker.forks) != 1 || forker.forks[0].Session.ID != registeredWorkingSession.ID || harness.launcher.launches != 0 {
		t.Fatalf("forks = %+v, fresh launches = %d", forker.forks, harness.launcher.launches)
	}
}

// TestMissingRegistrationFallsBackWithReason covers every lookup failure.
func TestMissingRegistrationFallsBackWithReason(t *testing.T) {
	cases := map[FallbackReason]error{
		FallbackNoRegistration:      ErrNoWorkingSession,
		FallbackDirectoryMissing:    fmt.Errorf("stat: %w", ErrWorkingDirectoryMissing),
		FallbackRegistrationInvalid: errors.New("decode working session"),
	}
	for reason, lookupErr := range cases {
		harness := newDeliveryHarness()
		forker := harness.enableWorkingSessions(fakeWorkingSessions{err: lookupErr})
		deliverOnce(t, harness)
		assertFreshFallback(t, harness, reason)
		if len(forker.forks) != 0 {
			t.Fatalf("%s: fork ran without a usable registration", reason)
		}
	}
}

// TestProviderWithoutForkFallsBack records that the provider cannot fork.
func TestProviderWithoutForkFallsBack(t *testing.T) {
	harness := newDeliveryHarness()
	harness.enableWorkingSessions(fakeWorkingSessions{session: registeredWorkingSession})
	harness.forker = nil
	deliverOnce(t, harness)
	assertFreshFallback(t, harness, FallbackForkUnsupported)
}

// TestForkThatNeverStartedFallsBackInSameAttempt answers the peer at once
// when the provider does not know the registered session.
func TestForkThatNeverStartedFallsBackInSameAttempt(t *testing.T) {
	harness := newDeliveryHarness()
	forker := harness.enableWorkingSessions(fakeWorkingSessions{session: registeredWorkingSession})
	forker.err = fmt.Errorf("claude fork: %w", ErrForkNotStarted)
	harness.launcher.acknowledge = true
	deliverOnce(t, harness)
	assertFreshFallback(t, harness, FallbackForkNotStarted)
	assertLastRecord(t, harness, OutcomeAcknowledged, FailureNone)
}

// TestForkThatStartedAndFailedIsNotRepeatedFresh keeps a started fork's
// failure under the normal retry policy instead of a second model turn.
func TestForkThatStartedAndFailedIsNotRepeatedFresh(t *testing.T) {
	harness := newDeliveryHarness()
	forker := harness.enableWorkingSessions(fakeWorkingSessions{session: registeredWorkingSession})
	forker.err = fmt.Errorf("codex fork: %w", fakeExitError{code: 1})
	deliverOnce(t, harness)
	assertTurnMode(t, harness, ReplyModeForked, FallbackNone)
	assertLastRecord(t, harness, OutcomeProviderFailed, FailureProviderExit)
	if harness.launcher.launches != 0 {
		t.Fatal("a started fork failure also ran a fresh turn")
	}
}

// TestParseWorkingSessionIDAcceptsOnlyCanonicalUUIDs blocks option injection.
func TestParseWorkingSessionIDAcceptsOnlyCanonicalUUIDs(t *testing.T) {
	if _, err := ParseWorkingSessionID(string(registeredWorkingSession.ID)); err != nil {
		t.Fatalf("canonical UUID rejected: %v", err)
	}
	for _, raw := range []string{"", "--dangerously-skip-permissions", "-3f1c2a4e-1111-4222-8333-944455556666",
		"{3f1c2a4e-1111-4222-8333-944455556666}", "3f1c2a4e111142228333944455556666", "my-thread-name"} {
		if _, err := ParseWorkingSessionID(raw); err == nil {
			t.Errorf("working session ID %q accepted", raw)
		}
	}
}

// assertFreshFallback checks that a fresh turn ran, was told why, and that
// the reason was journaled.
func assertFreshFallback(t *testing.T, harness *deliveryHarness, reason FallbackReason) {
	t.Helper()
	assertTurnMode(t, harness, ReplyModeFresh, reason)
	if harness.launcher.launches != 1 || harness.launcher.lastTurn.Fallback != reason {
		t.Fatalf("fallback turn = %+v after %d launches, want reason %q", harness.launcher.lastTurn, harness.launcher.launches, reason)
	}
}

// assertTurnMode checks the journaled mode and fallback of the last turn.
func assertTurnMode(t *testing.T, harness *deliveryHarness, mode ReplyMode, reason FallbackReason) {
	t.Helper()
	records := harness.journal.records
	if len(records) == 0 || records[len(records)-1].ReplyMode != mode || records[len(records)-1].Fallback != reason {
		t.Fatalf("journaled turns = %+v, want mode %q fallback %q", records, mode, reason)
	}
}
