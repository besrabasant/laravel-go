// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import (
	"errors"
	"fmt"
	"testing"
)

// TestAcknowledgementOutranksProviderExitStatus treats a message the turn
// acknowledged as handled even when the CLI then exited with an error.
func TestAcknowledgementOutranksProviderExitStatus(t *testing.T) {
	harness := newDeliveryHarness()
	harness.launcher.acknowledge = true
	harness.launcher.err = fakeExitError{code: 1}
	deliverOnce(t, harness)
	assertLastRecord(t, harness, OutcomeAcknowledged, FailureProviderExit)
	if _, kept := harness.state.schedule[41]; kept {
		t.Fatal("an acknowledged message kept its retry state")
	}
}

// TestMissingSessionIDBacksOffLikeAnUnacknowledgedTurn keeps a clean run
// without a session ID on the model-usage backoff instead of retrying every
// minute.
func TestMissingSessionIDBacksOffLikeAnUnacknowledgedTurn(t *testing.T) {
	harness := newDeliveryHarness()
	harness.launcher.err = fmt.Errorf("codex turn: %w", ErrSessionNotRecorded)
	deliverOnce(t, harness)
	assertLastRecord(t, harness, OutcomeNotAcknowledged, FailureSessionNotRecorded)
	assertNextAttempt(t, harness, unacknowledgedBackoff[0], 1)
}

// TestUnverifiableTurnRetriesSoon never counts an unreadable inbox as an
// acknowledgement or as a deliberate refusal.
func TestUnverifiableTurnRetriesSoon(t *testing.T) {
	harness := newDeliveryHarness()
	harness.inbox.failVerification = true
	deliverOnce(t, harness)
	assertLastRecord(t, harness, OutcomeBridgeUnavailable, FailureInboxUnreadable)
	assertNextAttempt(t, harness, RetryDelay, 0)
}

// TestAdapterFailureClassIsJournaled keeps the class a launcher adapter
// attached, such as a missing provider CLI.
func TestAdapterFailureClassIsJournaled(t *testing.T) {
	harness := newDeliveryHarness()
	harness.launcher.err = NewTurnFailure(FailureProviderNotFound, errors.New("codex: executable file not found"))
	deliverOnce(t, harness)
	assertLastRecord(t, harness, OutcomeProviderFailed, FailureProviderNotFound)
	assertNextAttempt(t, harness, RetryDelay, 0)
}
