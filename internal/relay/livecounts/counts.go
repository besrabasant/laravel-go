// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Package livecounts pushes the relay's pending counts to live subscribers,
// such as the local dashboard's event stream. It observes the relay core's
// activity notices (observer pattern), recomputes the counts from the read
// model once per burst of changes, and arms one timer at the next session
// request or join request expiry, so it never polls the database.
//
// The broker is in-process: with several relay instances, each one sees only
// its own mutations. A shared bus adapter (for example Postgres
// LISTEN/NOTIFY) behind [relay.ActivityObserver] would be needed there.
package livecounts

import "app/internal/relay"

// Counts is the only data sent to subscribers: three totals, with no message
// content, agent or session names, or identifiers.
type Counts struct {
	// PendingDeliveries counts unacknowledged receipts (message × recipient).
	PendingDeliveries int64 `json:"pendingDeliveries"`
	// PendingRequests counts pending session requests that have not expired.
	PendingRequests int64 `json:"pendingRequests"`
	// PendingEnrollments counts agents asking to join whose request has not expired.
	PendingEnrollments int64 `json:"pendingEnrollments"`
}

// countsOf keeps the totals of a read-model result.
func countsOf(pending relay.PendingCounts) Counts {
	return Counts{PendingDeliveries: pending.Deliveries, PendingRequests: pending.Requests, PendingEnrollments: pending.Enrollments}
}
