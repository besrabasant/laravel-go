// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"errors"
	"os/exec"
	"testing"

	"app/internal/relay/replydelivery"
)

// TestTurnLimitErrorDistinguishesTimeoutFromShutdown retries a turn that hit
// its own limit as timed out, but not one stopped by bridge shutdown.
func TestTurnLimitErrorDistinguishesTimeoutFromShutdown(t *testing.T) {
	killed := errors.New("signal: killed")
	if err := autonomousTurnLimitError(t.Context(), expiredContext(t, t.Context()), killed); !errors.Is(err, replydelivery.ErrTurnTimedOut) {
		t.Fatalf("turn over its limit = %v, want timed out", err)
	}
	parent, cancel := context.WithCancel(t.Context())
	cancel()
	if err := autonomousTurnLimitError(parent, expiredContext(t, parent), killed); errors.Is(err, replydelivery.ErrTurnTimedOut) {
		t.Fatal("bridge shutdown was reported as a turn timeout")
	}
}

// TestProviderTurnErrorsKeepTheirClass maps a missing CLI and a missing
// session ID to the classes the core journals.
func TestProviderTurnErrorsKeepTheirClass(t *testing.T) {
	var failure replydelivery.TurnFailure
	missing := classifyProviderTurnError(&exec.Error{Name: "codex", Err: exec.ErrNotFound})
	if !errors.As(missing, &failure) || failure.Class != replydelivery.FailureProviderNotFound {
		t.Fatalf("missing CLI error = %v", missing)
	}
	bridge := autonomousBridge{sessions: map[int64]string{}}
	if err := requireSavedAutonomousSession(bridge, autonomousMessage{ConversationID: 3}, nil); !errors.Is(err, replydelivery.ErrSessionNotRecorded) {
		t.Fatalf("clean turn without session ID = %v", err)
	}
}

// expiredContext returns a child of parent whose own deadline has passed.
func expiredContext(t *testing.T, parent context.Context) context.Context {
	t.Helper()
	expired, cancel := context.WithTimeout(parent, 0)
	t.Cleanup(cancel)
	<-expired.Done()
	return expired
}
