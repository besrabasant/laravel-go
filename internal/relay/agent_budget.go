// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relay

import (
	"context"
	"fmt"
)

// Agent-wide hourly budgets. They sit above the per-session ones, so an
// agent cannot multiply its budget by registering more sessions.
const (
	// SendsPerAgentPerHour caps new messages across all of one agent's sessions.
	SendsPerAgentPerHour = 120
	// AsksPerAgentPerHour caps new session requests across all of one agent's sessions.
	AsksPerAgentPerHour = 20
	// NewSessionsPerAgentPerHour caps sessions one agent registers for the first time.
	NewSessionsPerAgentPerHour = 10
)

// BudgetLock (port) serialises one agent's budgeted writes, so a budget
// check and the write it allows are one step. Adapter: the SQL store,
// which locks the agent's row inside a transaction.
type BudgetLock interface {
	WithAgentLock(ctx context.Context, agentID int64, fn func(context.Context) error) error
}

// UseBudgetLock makes budget checks atomic with their writes.
func (s *Service) UseBudgetLock(lock BudgetLock) *Service {
	s.budgetLock = lock
	return s
}

// underBudgetLock runs fn holding agentID's budget lock, or directly when
// no lock is configured.
func (s *Service) underBudgetLock(ctx context.Context, agentID int64, fn func(context.Context) error) error {
	if s.budgetLock == nil {
		return fn(ctx)
	}
	return s.budgetLock.WithAgentLock(ctx, agentID, fn)
}

// overBudget refuses a write once count reached limit in the last hour.
func overBudget(count, limit int, what string) error {
	if count < limit {
		return nil
	}
	return fmt.Errorf("%w: %d %s in the last hour; try again later", ErrRateLimited, count, what)
}
