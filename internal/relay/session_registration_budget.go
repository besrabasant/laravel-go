// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relay

import (
	"context"
	"time"

	"go.laravel.com/date"
)

// SessionRegistrationBudget (port) counts an agent's session
// registrations. Adapter: the SQL store.
type SessionRegistrationBudget interface {
	// SessionKnown reports whether the agent registered providerKey before.
	SessionKnown(ctx context.Context, agentID int64, providerKey string) (bool, error)
	// SessionsCreatedSince counts the agent's sessions first registered at
	// or after since.
	SessionsCreatedSince(ctx context.Context, agentID int64, since time.Time) (int, error)
}

// UseSessionRegistrationBudget limits new sessions per agent; without it
// registrations are unlimited.
func (s *Service) UseSessionRegistrationBudget(budget SessionRegistrationBudget) *Service {
	s.registrations = budget
	return s
}

// withinRegistrationBudget refuses a new session once the agent registered
// NewSessionsPerAgentPerHour in the last hour. Registering a known session
// again only rotates its secret and is always allowed.
func (s *Service) withinRegistrationBudget(ctx context.Context, agentID int64, providerKey string) error {
	if s.registrations == nil {
		return nil
	}
	if known, err := s.registrations.SessionKnown(ctx, agentID, providerKey); err != nil || known {
		return err
	}
	created, err := s.registrations.SessionsCreatedSince(ctx, agentID, date.Now(ctx).Add(-time.Hour))
	return errorOr(err, overBudget(created, NewSessionsPerAgentPerHour, "new sessions registered by this agent"))
}
