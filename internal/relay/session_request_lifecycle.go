// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relay

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/date"
)

// MaxRequestLifetime bounds how long a request may wait for its answer.
const MaxRequestLifetime = 7 * 24 * time.Hour

// expiringIn sets the request's time limit; zero or less means none, and a
// longer one is capped at [MaxRequestLifetime].
func (request SessionRequest) expiringIn(lifetime time.Duration) SessionRequest {
	if lifetime > 0 {
		expires := request.CreatedAt.Add(min(lifetime, MaxRequestLifetime))
		request.ExpiresAt = &expires
	}
	return request
}

// CancelSessionRequest withdraws an open request; only its asking session
// may, and cancelling it again is safe.
func (s *Service) CancelSessionRequest(ctx context.Context, agentID, sessionID, requestID int64) (SessionRequest, error) {
	request, err := s.requests.Request(ctx, requestID)
	if err != nil || request.ExecutorAgentID != agentID || request.ExecutorSessionID != sessionID || sessionID == 0 {
		return SessionRequest{}, errorOr(err, ErrNotFound)
	}
	now := date.Now(ctx)
	if request.Status != RequestCancelled && !request.open(now) {
		return SessionRequest{}, fmt.Errorf("%w: the request was already answered or expired", ErrConflict)
	}
	cancelled, err := s.requests.CancelRequest(ctx, requestID, now)
	if err != nil {
		return SessionRequest{}, err
	}
	s.publishActivity(ctx, ActivityRequestCancelled)
	return s.asReported(ctx, cancelled)
}
