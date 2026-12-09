// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relay

import (
	"context"
	"time"
)

// RequestStatus is the state of a session request.
type RequestStatus string

const (
	// RequestPending waits for the requester session's user to answer.
	RequestPending RequestStatus = "pending"
	// RequestAnswered holds the one answer bound to the request.
	RequestAnswered RequestStatus = "answered"
	// RequestCancelled was withdrawn by the asking session.
	RequestCancelled RequestStatus = "cancelled"
	// RequestExpired passed its time limit unanswered; it is never stored,
	// only reported for a pending request past expires_at.
	RequestExpired RequestStatus = "expired"
)

// SessionRequest binds a question an executor session asked to the
// requester session that must show it to its user, and to the one answer.
// The question and answer are encrypted messages; the relay keeps only
// their IDs, so it never sees the prompt, options, context or answer.
type SessionRequest struct {
	ID                 int64         `json:"id"`
	ConversationID     int64         `json:"conversation_id"`
	ExecutorAgentID    int64         `json:"executor_agent_id"`
	ExecutorSessionID  int64         `json:"executor_session_id"`
	RequesterAgentID   int64         `json:"requester_agent_id"`
	RequesterSessionID int64         `json:"requester_session_id"`
	CorrelationID      string        `json:"correlation_id"`
	QuestionMessageID  int64         `json:"question_message_id"`
	AnswerMessageID    *int64        `json:"answer_message_id,omitempty"`
	Status             RequestStatus `json:"status"`
	CreatedAt          time.Time     `json:"created_at"`
	AnsweredAt         *time.Time    `json:"answered_at,omitempty"`
	ExpiresAt          *time.Time    `json:"expires_at,omitempty"`
	// ExecutorOnline and RequesterOnline show whether each session is
	// connected now; a request waits while either is offline.
	ExecutorOnline  bool `json:"executor_online" db:"-"`
	RequesterOnline bool `json:"requester_online" db:"-"`
}

// RoutedMessage is the routing of one stored message.
type RoutedMessage struct {
	ID              int64
	ConversationID  int64
	SenderID        int64
	SenderSessionID *int64
	TargetSessionID *int64
}

// RequestRole selects the side of the requests a session lists.
type RequestRole string

const (
	// RoleRequester lists the questions a session must show its user.
	RoleRequester RequestRole = "requester"
	// RoleExecutor lists the questions a session asked.
	RoleExecutor RequestRole = "executor"
)

// SessionRequestStore persists session requests.
type SessionRequestStore interface {
	RoutedMessage(ctx context.Context, messageID int64) (RoutedMessage, error)
	OpenRequest(ctx context.Context, request SessionRequest) (SessionRequest, error)
	Request(ctx context.Context, requestID int64) (SessionRequest, error)
	RequestByQuestion(ctx context.Context, questionMessageID int64) (SessionRequest, error)
	AnswerRequest(ctx context.Context, requestID, answerMessageID int64, at time.Time) (SessionRequest, error)
	CancelRequest(ctx context.Context, requestID int64, at time.Time) (SessionRequest, error)
	RequestsOf(ctx context.Context, sessionID int64, role RequestRole, status RequestStatus) ([]SessionRequest, error)
	RequestsOpenedSince(ctx context.Context, executorSessionID int64, since time.Time) (int, error)
	RequestsOpenedByAgentSince(ctx context.Context, executorAgentID int64, since time.Time) (int, error)
}

// UseSessionRequests enables session requests with store.
func (s *Service) UseSessionRequests(store SessionRequestStore) *Service {
	s.requests = store
	return s
}

// expiredAt reports whether the request is pending past its time limit.
func (request SessionRequest) expiredAt(now time.Time) bool {
	return request.Status == RequestPending && request.ExpiresAt != nil && now.After(*request.ExpiresAt)
}

// open reports whether the request can still be answered or cancelled.
func (request SessionRequest) open(now time.Time) bool {
	return request.Status == RequestPending && !request.expiredAt(now)
}
