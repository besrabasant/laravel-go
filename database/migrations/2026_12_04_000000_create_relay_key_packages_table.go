package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createRelayKeyPackagesTable(ctx context.Context) error {
	return schema.Create(ctx, "relay_key_packages", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("agent_id").References("relay_agents").CascadeOnDelete()
		table.String("package_hash").Length(64).Unique()
		table.Text("key_package")
		table.Timestamp("expires_at")
		table.Timestamp("consumed_at").Nullable()
		table.Timestamps()
		table.Index("agent_id", "consumed_at", "expires_at")
	})
}
