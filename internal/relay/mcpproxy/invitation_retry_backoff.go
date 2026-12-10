// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"log/slog"
	"sync"
	"time"
)

// Invitation retry policy for inbox reads. A failed pending invitation is
// retried after invitationRetryBase, doubling up to invitationRetryCap,
// and quarantined after invitationQuarantineAfter consecutive failures
// (about forty minutes). Each retry costs a directory listing and a
// KeyPackage fetch of up to ~20 KB, so retrying on every inbox read
// loaded the relay without ever succeeding.
const (
	invitationRetryBase       = 5 * time.Second
	invitationRetryCap        = 10 * time.Minute
	invitationQuarantineAfter = 10
)

// invitationRetry is one pending invitation's failure record.
type invitationRetry struct {
	failures    int
	next        time.Time
	quarantined bool
}

// invitationRetries tracks, per invitation request ID and in this process
// only, when an inbox read may retry a failed invitation. A quarantined
// invitation is never retried by inbox reads in this process; creating a
// conversation still retries it, and a restarted bridge starts afresh.
type invitationRetries struct {
	mu    sync.Mutex
	state map[string]*invitationRetry
}

// newInvitationRetries returns an empty tracker.
func newInvitationRetries() *invitationRetries {
	return &invitationRetries{state: map[string]*invitationRetry{}}
}

// inboxInvitationRetries is the tracker the inbox read path uses.
var inboxInvitationRetries = newInvitationRetries()

// due returns the pending invitations an inbox read may retry at now, and
// forgets invitations that are no longer pending.
func (retries *invitationRetries) due(pending []PendingInvitation, now time.Time) []PendingInvitation {
	retries.mu.Lock()
	defer retries.mu.Unlock()
	retries.keepOnly(pending)
	var due []PendingInvitation
	for _, invitation := range pending {
		record := retries.state[invitation.RequestID]
		if record == nil || (!record.quarantined && !now.Before(record.next)) {
			due = append(due, invitation)
		}
	}
	return due
}

// keepOnly drops records of invitations no longer pending; the caller
// holds the lock.
func (retries *invitationRetries) keepOnly(pending []PendingInvitation) {
	still := make(map[string]bool, len(pending))
	for _, invitation := range pending {
		still[invitation.RequestID] = true
	}
	for requestID := range retries.state {
		if !still[requestID] {
			delete(retries.state, requestID)
		}
	}
}

// record notes one attempt's outcome: success clears the invitation's
// record; failure schedules the next attempt or quarantines it, logging
// the quarantine once.
func (retries *invitationRetries) record(invitation PendingInvitation, err error, now time.Time) {
	retries.mu.Lock()
	defer retries.mu.Unlock()
	if err == nil {
		delete(retries.state, invitation.RequestID)
		return
	}
	record := retries.recordOf(invitation.RequestID)
	record.failures++
	record.next = now.Add(invitationRetryDelay(record.failures))
	if record.failures >= invitationQuarantineAfter && !record.quarantined {
		record.quarantined = true
		slog.Warn("stopped retrying a pending MLS invitation; create the conversation again or restart the bridge to retry",
			"conversation_id", invitation.ConversationID, "target_agent_id", invitation.TargetAgentID, "failures", record.failures, "error", err)
	}
}

// recordOf returns the request's failure record, creating it; the caller
// holds the lock.
func (retries *invitationRetries) recordOf(requestID string) *invitationRetry {
	if retries.state[requestID] == nil {
		retries.state[requestID] = &invitationRetry{}
	}
	return retries.state[requestID]
}

// invitationRetryDelay is the wait after the given number of consecutive
// failures: 5 s, 10 s, 20 s ... capped at ten minutes.
func invitationRetryDelay(failures int) time.Duration {
	delay := invitationRetryBase
	for step := 1; step < failures && delay < invitationRetryCap; step++ {
		delay *= 2
	}
	return min(delay, invitationRetryCap)
}
