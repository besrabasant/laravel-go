// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relay

import (
	"context"
	"time"

	"go.laravel.com/date"
)

// SendsPerHour is how many new messages one session may send in an hour.
// A send without a session counts against its agent. Asks have their own,
// lower budget ([SessionAsksPerHour]).
const SendsPerHour = 60

// SendOrigin is who a send counts against: the sending session, or the
// agent when the send names no session.
type SendOrigin struct {
	AgentID   int64
	SessionID *int64
}

// SendBudgetStore (port) counts recent sends. Adapter: the SQL store.
type SendBudgetStore interface {
	// SentBefore reports whether the agent already stored a message with
	// this idempotency key, so repeating it is not a new send.
	SentBefore(ctx context.Context, agentID int64, key string) (bool, error)
	// SentSince counts the origin's messages created at or after since.
	SentSince(ctx context.Context, origin SendOrigin, since time.Time) (int, error)
	// AgentSentSince counts all of the agent's messages created at or after since.
	AgentSentSince(ctx context.Context, agentID int64, since time.Time) (int, error)
}

// UseSendBudget limits sends with store; without it sends are unlimited.
func (s *Service) UseSendBudget(store SendBudgetStore) *Service {
	s.sendBudget = store
	return s
}

// withinSendBudget refuses a new message once its origin sent
// SendsPerHour, or its agent SendsPerAgentPerHour, in the last hour. A
// repeat of a stored message is always allowed.
func (s *Service) withinSendBudget(ctx context.Context, message Message) error {
	if s.sendBudget == nil {
		return nil
	}
	if repeat, err := s.sendBudget.SentBefore(ctx, message.SenderID, message.IdempotencyKey); err != nil || repeat {
		return err
	}
	since := date.Now(ctx).Add(-time.Hour)
	origin := SendOrigin{AgentID: message.SenderID, SessionID: message.SenderSessionID}
	if err := s.originWithinBudget(ctx, origin, since); err != nil {
		return err
	}
	sent, err := s.sendBudget.AgentSentSince(ctx, message.SenderID, since)
	return errorOr(err, overBudget(sent, SendsPerAgentPerHour, "messages sent by this agent"))
}

// originWithinBudget refuses a send once the origin sent SendsPerHour.
func (s *Service) originWithinBudget(ctx context.Context, origin SendOrigin, since time.Time) error {
	sent, err := s.sendBudget.SentSince(ctx, origin, since)
	return errorOr(err, overBudget(sent, SendsPerHour, "messages sent"))
}
