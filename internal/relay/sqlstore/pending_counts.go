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

// enrollmentTable holds the requests of agents asking to join.
const enrollmentTable = "relay_agent_enrollments"

// PendingCounts reads the dashboard read model at now: unacknowledged
// receipts, pending session requests that have not expired, agents asking to
// join whose request has not expired, and the earliest expiry among those
// requests. It reads counts and timestamps only, never message content or
// identifiers.
func (*Store) PendingCounts(ctx context.Context, now time.Time) (relay.PendingCounts, error) {
	var counts relay.PendingCounts
	var err error
	if counts.Deliveries, err = count(ctx, db.Table("relay_message_receipts").WhereNull("acknowledged_at"), "pending relay deliveries"); err != nil {
		return relay.PendingCounts{}, err
	}
	if counts.Requests, err = count(ctx, livePendingRequests(now), "pending session requests"); err != nil {
		return relay.PendingCounts{}, err
	}
	if counts.Enrollments, err = count(ctx, livePendingEnrollments(now), "agents asking to join"); err != nil {
		return relay.PendingCounts{}, err
	}
	counts.NextExpiry, err = nextPendingExpiry(ctx, now)
	return counts, err
}

// count runs query's count, naming what it counts in the error.
func count(ctx context.Context, query *db.Query, what string) (int64, error) {
	total, err := query.Count(ctx)
	if err != nil {
		return 0, fmt.Errorf("count %s: %w", what, err)
	}
	return int64(total), nil
}

// livePendingRequests selects pending requests that have not expired at now.
// A request expires once now is after expires_at, so one expiring exactly
// at now still counts, matching the service's own expiry rule.
func livePendingRequests(now time.Time) *db.Query {
	return db.Table(requestTable).WhereEq("status", string(relay.RequestPending)).
		WhereGroup(func(q *db.Query) *db.Query { return q.WhereNull("expires_at").OrWhereGe("expires_at", now) })
}

// livePendingEnrollments selects join requests still waiting for the owner at
// now. A join request expires at expires_at, the same rule as the page that
// lists them.
func livePendingEnrollments(now time.Time) *db.Query {
	return db.Table(enrollmentTable).WhereEq("state", relay.EnrollmentPending).Where("expires_at", ">", now)
}

// nextPendingExpiry returns the earliest expiry among live session requests
// and join requests, or nil when none has a time limit.
func nextPendingExpiry(ctx context.Context, now time.Time) (*time.Time, error) {
	request, err := earliest(ctx, livePendingRequests(now).WhereNotNull("expires_at"), "session request")
	if err != nil {
		return nil, err
	}
	enrollment, err := earliest(ctx, livePendingEnrollments(now), "join request")
	if err != nil || request == nil || (enrollment != nil && enrollment.Before(*request)) {
		return enrollment, err
	}
	return request, nil
}

// earliest returns the smallest expires_at query selects, or nil when it
// selects nothing.
func earliest(ctx context.Context, query *db.Query, what string) (*time.Time, error) {
	next, err := query.OrderBy("expires_at").Value[*time.Time](ctx, "expires_at")
	if err = mapNotFound(err); err == relay.ErrNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read next %s expiry: %w", what, err)
	}
	return next, nil
}

var _ relay.PendingCountStore = (*Store)(nil)
