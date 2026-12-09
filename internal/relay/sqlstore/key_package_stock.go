// SPDX-License-Identifier: MIT
// Version: 1.0.0

package sqlstore

import (
	"context"
	"time"

	"go.laravel.com/db"
)

// UnusedKeyPackages counts the agent's KeyPackages neither consumed nor
// expired at now.
func (*Store) UnusedKeyPackages(ctx context.Context, agentID int64, now time.Time) (int, error) {
	return db.Table("relay_key_packages").WhereEq("agent_id", agentID).
		WhereNull("consumed_at").Where("expires_at", ">", now).Count(ctx)
}
