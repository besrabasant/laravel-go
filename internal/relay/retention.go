// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relay

import (
	"context"
	"fmt"
	"time"
)

// RetentionStore deletes records the relay no longer needs. Adapter:
// sqlstore.Store.
type RetentionStore interface {
	// CountDeliveredBefore counts messages created before cutoff whose
	// every receipt is acknowledged.
	CountDeliveredBefore(ctx context.Context, cutoff time.Time) (int64, error)
	// DeleteDeliveredBefore deletes those messages and their receipts.
	DeleteDeliveredBefore(ctx context.Context, cutoff time.Time) (int64, error)
	// PruneSessions deletes sessions revoked, or not seen, before cutoff
	// that no unacknowledged message or pending request still names.
	PruneSessions(ctx context.Context, cutoff time.Time) (int64, error)
	// PruneSessionRequests deletes answered or cancelled requests last
	// changed before cutoff, and pending ones that expired before it.
	PruneSessionRequests(ctx context.Context, cutoff time.Time) (int64, error)
}

// SessionPruneResult counts what one session prune deleted.
type SessionPruneResult struct {
	Sessions int64
	Requests int64
}

// UseRetention enables delivered-message purges and session pruning.
func (s *Service) UseRetention(store RetentionStore) *Service {
	s.retention = store
	return s
}

// DeliveredMessagesBefore counts messages created before cutoff that every
// recipient has acknowledged.
func (s *Service) DeliveredMessagesBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	if cutoff.IsZero() {
		return 0, fmt.Errorf("%w: message cutoff is required", ErrInvalid)
	}
	return s.retention.CountDeliveredBefore(ctx, cutoff)
}

// PurgeDeliveredMessagesBefore deletes messages created before cutoff that
// every recipient has acknowledged, so a message still waiting in an inbox
// is never lost, and reports an activity notice when any were deleted.
func (s *Service) PurgeDeliveredMessagesBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	if cutoff.IsZero() {
		return 0, fmt.Errorf("%w: message cutoff is required", ErrInvalid)
	}
	deleted, err := s.retention.DeleteDeliveredBefore(ctx, cutoff)
	if err == nil && deleted > 0 {
		s.publishActivity(ctx, ActivityMessagesPurged)
	}
	return deleted, err
}

// PruneSessions deletes ended or abandoned sessions and finished session
// requests older than retention. Requests go first, so a session whose
// last requests are pruned in the same run can go too.
func (s *Service) PruneSessions(ctx context.Context, retention time.Duration, now time.Time) (SessionPruneResult, error) {
	if retention <= 0 {
		return SessionPruneResult{}, fmt.Errorf("%w: session retention must be positive", ErrInvalid)
	}
	cutoff := now.Add(-retention)
	requests, err := s.retention.PruneSessionRequests(ctx, cutoff)
	if err != nil {
		return SessionPruneResult{}, err
	}
	sessions, err := s.retention.PruneSessions(ctx, cutoff)
	return SessionPruneResult{Sessions: sessions, Requests: requests}, err
}
