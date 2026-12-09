// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relay

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/date"
)

// SessionRequestFor returns one request, found by its ID or its question
// message, to its executor or requester session; any other caller gets
// [ErrNotFound], so a request's existence does not leak.
func (s *Service) SessionRequestFor(ctx context.Context, agentID, sessionID, requestID, questionMessageID int64) (SessionRequest, error) {
	request, err := s.findRequest(ctx, requestID, questionMessageID)
	if err != nil || !partyTo(request, agentID, sessionID) {
		return SessionRequest{}, errorOr(err, ErrNotFound)
	}
	return s.withPresence(ctx, request)
}

// SessionRequestsFor lists the caller session's requests on one side.
func (s *Service) SessionRequestsFor(ctx context.Context, sessionID int64, role RequestRole, status RequestStatus) ([]SessionRequest, error) {
	if sessionID == 0 || (role != RoleRequester && role != RoleExecutor) {
		return nil, fmt.Errorf("%w: a registered session and role requester or executor are required", ErrInvalid)
	}
	requests, err := s.requests.RequestsOf(ctx, sessionID, role, status)
	for index := range requests {
		if err == nil {
			requests[index], err = s.withPresence(ctx, requests[index])
		}
	}
	return requests, err
}

// findRequest reads a request by ID, else by question message.
func (s *Service) findRequest(ctx context.Context, requestID, questionMessageID int64) (SessionRequest, error) {
	if requestID > 0 {
		return s.requests.Request(ctx, requestID)
	}
	if questionMessageID > 0 {
		return s.requests.RequestByQuestion(ctx, questionMessageID)
	}
	return SessionRequest{}, fmt.Errorf("%w: request_id or question_message_id is required", ErrInvalid)
}

// partyTo reports whether the caller is the request's executor or requester session.
func partyTo(request SessionRequest, agentID, sessionID int64) bool {
	executor := request.ExecutorAgentID == agentID && request.ExecutorSessionID == sessionID
	requester := request.RequesterAgentID == agentID && request.RequesterSessionID == sessionID
	return sessionID != 0 && (executor || requester)
}

// withPresence fills whether each session is online now.
func (s *Service) withPresence(ctx context.Context, request SessionRequest) (SessionRequest, error) {
	now := date.Now(ctx)
	var err error
	request.ExecutorOnline, err = s.sessionOnline(ctx, request.ExecutorAgentID, request.ExecutorSessionID, now)
	if err == nil {
		request.RequesterOnline, err = s.sessionOnline(ctx, request.RequesterAgentID, request.RequesterSessionID, now)
	}
	return request, err
}

// sessionOnline reports whether one session of agentID is online.
func (s *Service) sessionOnline(ctx context.Context, agentID, sessionID int64, now time.Time) (bool, error) {
	sessions, err := s.sessions.SessionsOf(ctx, agentID)
	for _, session := range sessions {
		if session.ID == sessionID {
			return online(session.LastSeenAt, now), err
		}
	}
	return false, err
}
