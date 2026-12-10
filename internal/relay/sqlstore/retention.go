// SPDX-License-Identifier: MIT
// Version: 1.0.0

package sqlstore

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/db"

	"app/internal/relay"
)

// Retention conditions. Each subquery names the outer table, so it works
// the same on SQLite, PostgreSQL, MySQL and MariaDB.
const (
	// fullyAcknowledged keeps a message while any receipt still waits.
	fullyAcknowledged = "NOT EXISTS (SELECT 1 FROM relay_message_receipts WHERE relay_message_receipts.message_id = relay_messages.id AND relay_message_receipts.acknowledged_at IS NULL)"
	// sessionEnded selects sessions revoked, or last seen (or created,
	// when never seen), before the cutoff given twice.
	sessionEnded = "(revoked_at < ? OR (revoked_at IS NULL AND COALESCE(last_seen_at, created_at) < ?))"
	// sessionUnreferenced keeps a session an unacknowledged targeted
	// message or a pending request still names.
	sessionUnreferenced = "NOT EXISTS (SELECT 1 FROM relay_message_receipts WHERE relay_message_receipts.target_session_id = relay_sessions.id AND relay_message_receipts.acknowledged_at IS NULL)" +
		" AND NOT EXISTS (SELECT 1 FROM relay_session_requests WHERE relay_session_requests.status = 'pending'" +
		" AND (relay_session_requests.requester_session_id = relay_sessions.id OR relay_session_requests.executor_session_id = relay_sessions.id))"
	// requestFinished selects answered or cancelled requests last changed
	// before the cutoff, and pending ones that expired before it.
	requestFinished = "((status <> 'pending' AND updated_at < ?) OR (status = 'pending' AND expires_at IS NOT NULL AND expires_at < ?))"
)

// deliveredBefore selects fully acknowledged messages created before cutoff.
func deliveredBefore(cutoff time.Time) *db.Query {
	return db.Table("relay_messages").WhereLt("created_at", cutoff).WhereRaw(fullyAcknowledged)
}

// CountDeliveredBefore counts fully acknowledged messages before cutoff.
func (*Store) CountDeliveredBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	count, err := deliveredBefore(cutoff).Count(ctx)
	if err != nil {
		return 0, fmt.Errorf("count delivered relay messages before cutoff: %w", err)
	}
	return int64(count), nil
}

// DeleteDeliveredBefore deletes fully acknowledged messages before cutoff;
// their receipts go with them through the foreign key.
func (*Store) DeleteDeliveredBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	deleted, err := deliveredBefore(cutoff).Delete(ctx)
	if err != nil {
		return 0, fmt.Errorf("purge delivered relay messages before cutoff: %w", err)
	}
	return deleted, nil
}

// PruneSessions deletes ended sessions nothing still waits for.
func (*Store) PruneSessions(ctx context.Context, cutoff time.Time) (int64, error) {
	deleted, err := db.Table("relay_sessions").WhereRaw(sessionEnded, cutoff, cutoff).WhereRaw(sessionUnreferenced).Delete(ctx)
	if err != nil {
		return 0, fmt.Errorf("prune relay sessions: %w", err)
	}
	return deleted, nil
}

// PruneSessionRequests deletes finished requests older than cutoff.
func (*Store) PruneSessionRequests(ctx context.Context, cutoff time.Time) (int64, error) {
	deleted, err := db.Table(requestTable).WhereRaw(requestFinished, cutoff, cutoff).Delete(ctx)
	if err != nil {
		return 0, fmt.Errorf("prune relay session requests: %w", err)
	}
	return deleted, nil
}

// Compile-time check that the store serves the retention port.
var _ relay.RetentionStore = (*Store)(nil)
