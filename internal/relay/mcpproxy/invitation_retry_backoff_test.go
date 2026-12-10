// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestInvitationRetryDelayDoublesUpToTheCap(t *testing.T) {
	want := []time.Duration{5 * time.Second, 10 * time.Second, 20 * time.Second, 40 * time.Second}
	for index, delay := range want {
		if got := invitationRetryDelay(index + 1); got != delay {
			t.Fatalf("delay after %d failures = %v, want %v", index+1, got, delay)
		}
	}
	if got := invitationRetryDelay(50); got != invitationRetryCap {
		t.Fatalf("delay after 50 failures = %v, want the cap", got)
	}
}

func TestAFailedInvitationWaitsItsBackoff(t *testing.T) {
	retries, invitation, start := newInvitationRetries(), PendingInvitation{RequestID: "a"}, time.Unix(1000, 0)
	retries.record(invitation, errors.New("no package"), start)
	if len(retries.due([]PendingInvitation{invitation}, start.Add(4*time.Second))) != 0 {
		t.Fatal("retried before its backoff passed")
	}
	if len(retries.due([]PendingInvitation{invitation}, start.Add(5*time.Second))) != 1 {
		t.Fatal("not retried once its backoff passed")
	}
}

func TestARepeatedlyFailingInvitationIsQuarantined(t *testing.T) {
	retries, invitation, now := newInvitationRetries(), PendingInvitation{RequestID: "a"}, time.Unix(1000, 0)
	for range invitationQuarantineAfter {
		retries.record(invitation, errors.New("no package"), now)
	}
	if len(retries.due([]PendingInvitation{invitation}, now.Add(24*time.Hour))) != 0 {
		t.Fatal("a quarantined invitation was retried")
	}
	retries.due(nil, now)
	if len(retries.due([]PendingInvitation{invitation}, now)) != 1 {
		t.Fatal("an invitation pending again after it completed was not retried")
	}
}

func TestInboxReadsSurviveAFailingInvitation(t *testing.T) {
	var attempts atomic.Int32
	remote := connectInvitationRelay(t, newExpiringInvitationRelay(&attempts))
	crypto, retries := pendingRecoveryClient(), newInvitationRetries()
	for range 3 {
		if err := recoverInvitationsForInbox(context.Background(), remote, crypto, retries); err != nil {
			t.Fatalf("a failing invitation failed the inbox read: %v", err)
		}
	}
	if attempts.Load() != 1 || len(crypto.invited) != 0 {
		t.Fatalf("package fetches = %d, invited = %d; want 1 and 0", attempts.Load(), len(crypto.invited))
	}
}
