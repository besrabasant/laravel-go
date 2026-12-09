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

// PendingCounts reads the dashboard read model at now: unacknowledged
// receipts, pending session requests that have not expired, and the earliest
// expiry among those requests. It reads counts and one timestamp only, never
// message content or identifiers.
func (*Store) PendingCounts(ctx context.Context, now time.Time) (relay.PendingCounts, error) {
	deliveries, err := db.Table("relay_message_receipts").WhereNull("acknowledged_at").Count(ctx)
	if err != nil {
		return relay.PendingCounts{}, fmt.Errorf("count pending relay deliveries: %w", err)
	}
	requests, err := livePendingRequests(now).Count(ctx)
	if err != nil {
		return relay.PendingCounts{}, fmt.Errorf("count pending session requests: %w", err)
	}
	next, err := nextRequestExpiry(ctx, now)
	if err != nil {
		return relay.PendingCounts{}, err
	}
	return relay.PendingCounts{Deliveries: int64(deliveries), Requests: int64(requests), NextExpiry: next}, nil
}

// livePendingRequests selects pending requests that have not expired at now.
// A request expires once now is after expires_at, so one expiring exactly
// at now still counts, matching the service's own expiry rule.
func livePendingRequests(now time.Time) *db.Query {
	return db.Table(requestTable).WhereEq("status", string(relay.RequestPending)).
		WhereGroup(func(q *db.Query) *db.Query { return q.WhereNull("expires_at").OrWhereGe("expires_at", now) })
}

// nextRequestExpiry returns the earliest expires_at among live pending
// requests, or nil when none has a time limit.
func nextRequestExpiry(ctx context.Context, now time.Time) (*time.Time, error) {
	next, err := livePendingRequests(now).WhereNotNull("expires_at").OrderBy("expires_at").Value[*time.Time](ctx, "expires_at")
	if err = mapNotFound(err); err == relay.ErrNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read next session request expiry: %w", err)
	}
	return next, nil
}

var _ relay.PendingCountStore = (*Store)(nil)
