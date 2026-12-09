// SPDX-License-Identifier: MIT
// Version: 1.0.0

package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addEnrollmentGroups lets one approval cover several agents set up
// together: a request may name the request that leads its group.
func addEnrollmentGroups(ctx context.Context) error {
	return schema.Alter(ctx, "relay_agent_enrollments", func(table *schema.Blueprint) {
		table.String("group_id").Default("").Index()
	})
}
