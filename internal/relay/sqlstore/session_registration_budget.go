// SPDX-License-Identifier: MIT
// Version: 1.0.0

package sqlstore

import (
	"context"
	"time"

	"go.laravel.com/db"

	"app/internal/relay"
)

// SessionKnown reports whether the agent registered providerKey before.
func (*Store) SessionKnown(ctx context.Context, agentID int64, providerKey string) (bool, error) {
	count, err := db.Table("relay_sessions").WhereEq("agent_id", agentID).WhereEq("provider_key", providerKey).Count(ctx)
	return count > 0, err
}

// SessionsCreatedSince counts the agent's sessions first registered at or
// after since.
func (*Store) SessionsCreatedSince(ctx context.Context, agentID int64, since time.Time) (int, error) {
	return db.Table("relay_sessions").WhereEq("agent_id", agentID).Where("created_at", ">=", since).Count(ctx)
}

var _ relay.SessionRegistrationBudget = (*Store)(nil)
