package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createAgentEnrollmentsTable(ctx context.Context) error {
	return schema.Create(ctx, "relay_agent_enrollments", func(table *schema.Blueprint) {
		table.ID()
		table.String("request_id").Unique()
		table.String("name")
		table.String("client")
		table.String("user_code").Unique()
		table.String("device_code_hash")
		table.String("state")
		table.ForeignID("agent_id").Nullable().References("relay_agents").NullOnDelete()
		table.Timestamp("expires_at")
		table.Timestamp("created_at")
		table.Timestamp("updated_at")
		table.Index("state", "expires_at")
	})
}
