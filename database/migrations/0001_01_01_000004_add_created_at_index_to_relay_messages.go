package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addCreatedAtIndexToRelayMessages(ctx context.Context) error {
	return schema.Alter(ctx, "relay_messages", func(table *schema.Blueprint) {
		table.Index("created_at")
	})
}
