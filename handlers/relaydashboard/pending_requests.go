// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relaydashboard

import (
	"context"
	"time"

	"go.laravel.com/db"

	"app/internal/relay"
)

// pendingRequestLimit caps the session requests listed on the dashboard.
const pendingRequestLimit = 100

// PendingRequest is one session question still waiting for an answer:
// routing metadata only, never the question or its answer.
type PendingRequest struct {
	ID                 int64      `json:"id"`
	ConversationID     int64      `json:"conversationId"`
	Requester          string     `json:"requester"`
	RequesterSessionID int64      `json:"requesterSessionId"`
	Executor           string     `json:"executor"`
	ExecutorSessionID  int64      `json:"executorSessionId"`
	CreatedAt          time.Time  `json:"createdAt"`
	ExpiresAt          *time.Time `json:"expiresAt,omitempty"`
}

// pendingRequestRow is one pending session request with its agents' names.
type pendingRequestRow struct {
	ID                 int64      `db:"id"`
	ConversationID     int64      `db:"conversation_id"`
	Requester          string     `db:"requester"`
	RequesterSessionID int64      `db:"requester_session_id"`
	Executor           string     `db:"executor"`
	ExecutorSessionID  int64      `db:"executor_session_id"`
	CreatedAt          time.Time  `db:"created_at"`
	ExpiresAt          *time.Time `db:"expires_at"`
}

// loadPendingRequests lists session requests still pending and not expired
// at now, newest first, matching the live pending-requests total.
func loadPendingRequests(ctx context.Context, now time.Time) ([]PendingRequest, error) {
	rows, err := db.Table("relay_session_requests").
		Join("relay_agents as requesters", "requesters.id", "=", "relay_session_requests.requester_agent_id").
		Join("relay_agents as executors", "executors.id", "=", "relay_session_requests.executor_agent_id").
		Select("relay_session_requests.id", "relay_session_requests.conversation_id", "requesters.name as requester",
			"relay_session_requests.requester_session_id", "executors.name as executor",
			"relay_session_requests.executor_session_id", "relay_session_requests.created_at", "relay_session_requests.expires_at").
		WhereEq("relay_session_requests.status", string(relay.RequestPending)).
		WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereNull("relay_session_requests.expires_at").OrWhereGe("relay_session_requests.expires_at", now)
		}).
		OrderByDesc("relay_session_requests.id").Limit(pendingRequestLimit).Get[pendingRequestRow](ctx)
	return pendingRequests(rows), err
}

// pendingRequests converts rows to the dashboard shape.
func pendingRequests(rows []pendingRequestRow) []PendingRequest {
	requests := make([]PendingRequest, 0, len(rows))
	for _, row := range rows {
		requests = append(requests, PendingRequest(row))
	}
	return requests
}
