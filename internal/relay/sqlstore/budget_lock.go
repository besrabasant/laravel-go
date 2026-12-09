// SPDX-License-Identifier: MIT
// Version: 1.0.0

package sqlstore

import (
	"context"

	"go.laravel.com/db"

	"app/internal/relay"
)

// budgetLockAttempts retries a transaction that lost a lock race, which
// SQLite reports as busy.
const budgetLockAttempts = 3

// WithAgentLock runs fn in a transaction that holds the agent's row lock,
// so concurrent budgeted writes of one agent run one at a time.
func (*Store) WithAgentLock(ctx context.Context, agentID int64, fn func(context.Context) error) error {
	return db.TransactionWithAttempts(ctx, budgetLockAttempts, func(ctx context.Context) error {
		if _, err := db.Table("relay_agents").WhereEq("id", agentID).LockForUpdate().Count(ctx); err != nil {
			return err
		}
		return fn(ctx)
	})
}

var _ relay.BudgetLock = (*Store)(nil)
