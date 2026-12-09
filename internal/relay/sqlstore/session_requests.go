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

// requestTable is the session request table.
const requestTable = "relay_session_requests"

// RoutedMessage reads one message's routing.
func (*Store) RoutedMessage(ctx context.Context, messageID int64) (relay.RoutedMessage, error) {
	message, err := db.Table("relay_messages").
		Select("id", "conversation_id", "sender_id", "sender_session_id", "target_session_id").
		WhereEq("id", messageID).First[relay.RoutedMessage](ctx)
	return message, mapNotFound(err)
}

// OpenRequest inserts the request, or returns the executor's earlier one
// with the same correlation ID when it is for the same question.
func (store *Store) OpenRequest(ctx context.Context, request relay.SessionRequest) (relay.SessionRequest, error) {
	earlier, err := db.Table(requestTable).WhereEq("executor_agent_id", request.ExecutorAgentID).
		WhereEq("correlation_id", request.CorrelationID).First[relay.SessionRequest](ctx)
	if err = mapNotFound(err); err == nil {
		return sameQuestion(earlier, request)
	}
	if err != relay.ErrNotFound {
		return relay.SessionRequest{}, err
	}
	id, err := db.Table(requestTable).InsertGetID(ctx, requestValues(request))
	if err != nil {
		return relay.SessionRequest{}, fmt.Errorf("%w: open session request: %w", relay.ErrConflict, err)
	}
	return store.Request(ctx, id)
}

// sameQuestion accepts a repeated open of the same question.
func sameQuestion(earlier, request relay.SessionRequest) (relay.SessionRequest, error) {
	if earlier.QuestionMessageID != request.QuestionMessageID || earlier.ExecutorSessionID != request.ExecutorSessionID {
		return relay.SessionRequest{}, fmt.Errorf("%w: correlation ID already names another question", relay.ErrConflict)
	}
	return earlier, nil
}

// requestValues maps a new request to its row.
func requestValues(request relay.SessionRequest) db.Values {
	return db.Values{
		"conversation_id": request.ConversationID, "executor_agent_id": request.ExecutorAgentID,
		"executor_session_id": request.ExecutorSessionID, "requester_agent_id": request.RequesterAgentID,
		"requester_session_id": request.RequesterSessionID, "correlation_id": request.CorrelationID,
		"question_message_id": request.QuestionMessageID, "status": string(request.Status),
		"created_at": request.CreatedAt, "updated_at": request.CreatedAt, "expires_at": request.ExpiresAt,
	}
}

// RequestsOpenedSince counts the requests the executor session opened at
// or after since.
func (*Store) RequestsOpenedSince(ctx context.Context, executorSessionID int64, since time.Time) (int, error) {
	return db.Table(requestTable).WhereEq("executor_session_id", executorSessionID).Where("created_at", ">=", since).Count(ctx)
}

// RequestsOpenedByAgentSince counts the requests all of the executor
// agent's sessions opened at or after since.
func (*Store) RequestsOpenedByAgentSince(ctx context.Context, executorAgentID int64, since time.Time) (int, error) {
	return db.Table(requestTable).WhereEq("executor_agent_id", executorAgentID).Where("created_at", ">=", since).Count(ctx)
}

// Request reads one request.
func (*Store) Request(ctx context.Context, requestID int64) (relay.SessionRequest, error) {
	request, err := db.Table(requestTable).WhereEq("id", requestID).First[relay.SessionRequest](ctx)
	return request, mapNotFound(err)
}

// RequestByQuestion reads the request its question message opened.
func (*Store) RequestByQuestion(ctx context.Context, questionMessageID int64) (relay.SessionRequest, error) {
	request, err := db.Table(requestTable).WhereEq("question_message_id", questionMessageID).First[relay.SessionRequest](ctx)
	return request, mapNotFound(err)
}

// AnswerRequest binds the answer to a pending request; the same answer again
// returns the request, and any other answer conflicts.
func (store *Store) AnswerRequest(ctx context.Context, requestID, answerMessageID int64, at time.Time) (relay.SessionRequest, error) {
	updated, err := db.Table(requestTable).WhereEq("id", requestID).WhereEq("status", string(relay.RequestPending)).
		Update(ctx, db.Values{"status": string(relay.RequestAnswered), "answer_message_id": answerMessageID, "answered_at": at, "updated_at": at})
	if err != nil {
		return relay.SessionRequest{}, fmt.Errorf("answer session request: %w", err)
	}
	request, err := store.Request(ctx, requestID)
	if err == nil && updated == 0 && (request.AnswerMessageID == nil || *request.AnswerMessageID != answerMessageID) {
		return relay.SessionRequest{}, fmt.Errorf("%w: the request already has another answer", relay.ErrConflict)
	}
	return request, err
}

// RequestsOf lists a session's requests on one side, newest first; an
// empty status lists all.
func (*Store) RequestsOf(ctx context.Context, sessionID int64, role relay.RequestRole, status relay.RequestStatus) ([]relay.SessionRequest, error) {
	query := db.Table(requestTable).WhereEq(string(role)+"_session_id", sessionID)
	if status != "" {
		query = query.WhereEq("status", string(status))
	}
	requests, err := query.OrderByDesc("id").Limit(100).Get[relay.SessionRequest](ctx)
	if err != nil {
		return nil, fmt.Errorf("list session requests: %w", err)
	}
	return requests, nil
}

// CancelRequest marks a pending request cancelled; a request that is not
// pending is returned as it is.
func (store *Store) CancelRequest(ctx context.Context, requestID int64, at time.Time) (relay.SessionRequest, error) {
	_, err := db.Table(requestTable).WhereEq("id", requestID).WhereEq("status", string(relay.RequestPending)).
		Update(ctx, db.Values{"status": string(relay.RequestCancelled), "updated_at": at})
	if err != nil {
		return relay.SessionRequest{}, fmt.Errorf("cancel session request: %w", err)
	}
	return store.Request(ctx, requestID)
}
