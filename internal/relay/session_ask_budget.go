// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relay

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/date"
)

// SessionAsksPerHour is how many new questions one session may open in an
// hour, so a peer cannot flood another session's user.
const SessionAsksPerHour = 10

// withinAskBudget refuses a new request once the asking session opened
// SessionAsksPerHour in the last hour. Opening an existing request again
// is a repeat, not a new ask, and is always allowed.
func (s *Service) withinAskBudget(ctx context.Context, question RoutedMessage) error {
	if _, err := s.requests.RequestByQuestion(ctx, question.ID); err == nil {
		return nil
	}
	since := date.Now(ctx).Add(-time.Hour)
	opened, err := s.requests.RequestsOpenedSince(ctx, *question.SenderSessionID, since)
	if err != nil {
		return err
	}
	if opened >= SessionAsksPerHour {
		return fmt.Errorf("%w: this session asked %d questions in the last hour; try again later", ErrRateLimited, opened)
	}
	return nil
}
