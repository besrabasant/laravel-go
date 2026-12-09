// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relay

import (
	"context"
	"time"
)

// ActivityChange names a committed relay mutation that can change the
// dashboard's pending counts. It carries no identifiers or content: an
// observer learns only that something changed and re-reads the counts.
type ActivityChange string

const (
	// ActivityMessageSent follows a stored message and its delivery receipts.
	ActivityMessageSent ActivityChange = "message_sent"
	// ActivityMessageAcknowledged follows a successful acknowledgement.
	ActivityMessageAcknowledged ActivityChange = "message_acknowledged"
	// ActivityMemberRemoved follows a removal commit, which adds receipts for
	// the remaining members and drops the removed member's receipts.
	ActivityMemberRemoved ActivityChange = "member_removed"
	// ActivityMessagesPurged follows a retention purge that deleted messages
	// (and with them their receipts).
	ActivityMessagesPurged ActivityChange = "messages_purged"
	// ActivityRequestOpened follows a stored session request.
	ActivityRequestOpened ActivityChange = "request_opened"
	// ActivityRequestAnswered follows an answer bound to a session request.
	ActivityRequestAnswered ActivityChange = "request_answered"
	// ActivityRequestCancelled follows a withdrawn session request.
	ActivityRequestCancelled ActivityChange = "request_cancelled"
	// ActivityEnrollmentRequested follows a stored request from an agent asking to join.
	ActivityEnrollmentRequested ActivityChange = "enrollment_requested"
	// ActivityEnrollmentDecided follows the owner approving or rejecting an agent asking to join.
	ActivityEnrollmentDecided ActivityChange = "enrollment_decided"
)

// ActivityObserver is the driven port (observer pattern) told after each
// committed mutation that can change pending counts. Calls are made
// synchronously on the mutating request's goroutine, after the store has
// committed, so an implementation must return quickly and must not fail the
// mutation: it is a best-effort hint, never part of durable success.
type ActivityObserver interface {
	ActivityChanged(ctx context.Context, change ActivityChange)
}

// PendingCounts is a point-in-time read of the relay's outstanding work.
type PendingCounts struct {
	// Deliveries counts unacknowledged receipts: one per message and recipient.
	Deliveries int64
	// Requests counts pending session requests that have not expired.
	Requests int64
	// Enrollments counts agents asking to join whose request is pending and
	// has not expired.
	Enrollments int64
	// NextExpiry is the earliest expiry among the counted session requests
	// and join requests, or nil when none of them has a time limit.
	NextExpiry *time.Time
}

// PendingCountStore is the read-model port behind [PendingCounts]. A session
// request pending with expires_at before now is expired and is not counted,
// nor is a join request whose expires_at is not after now.
type PendingCountStore interface {
	PendingCounts(ctx context.Context, now time.Time) (PendingCounts, error)
}

// UseActivityObserver registers the observer told about count-changing
// mutations; nil disables the notices.
func (s *Service) UseActivityObserver(observer ActivityObserver) *Service {
	s.activity = observer
	return s
}

// publishActivity tells the observer, when one is set, about change.
func (s *Service) publishActivity(ctx context.Context, change ActivityChange) {
	if s.activity != nil {
		s.activity.ActivityChanged(ctx, change)
	}
}

// observed publishes change when err is nil and returns err unchanged.
func (s *Service) observed(ctx context.Context, change ActivityChange, err error) error {
	if err == nil {
		s.publishActivity(ctx, change)
	}
	return err
}
