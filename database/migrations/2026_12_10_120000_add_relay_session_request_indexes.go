// SPDX-License-Identifier: MIT
// Version: 1.0.0

package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addRelaySessionRequestIndexes indexes the session request reads that
// otherwise scan the whole table: each window's offer poller lists its
// requests by (requester or executor session, status) newest id first,
// and the ask budget counts an agent's requests since a time.
func addRelaySessionRequestIndexes(ctx context.Context) error {
	return schema.Alter(ctx, "relay_session_requests", func(table *schema.Blueprint) {
		table.Index("requester_session_id", "status", "id")
		table.Index("executor_session_id", "status", "id")
		table.Index("executor_agent_id", "created_at")
	})
}
