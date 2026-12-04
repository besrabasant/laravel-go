package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addIdempotentKeyPackageConsumption(ctx context.Context) error {
	return schema.Alter(ctx, "relay_key_packages", func(table *schema.Blueprint) {
		table.ForeignID("consumed_by").Nullable()
		table.ForeignID("consumed_conversation_id").Nullable()
		table.String("consumption_request_id").Length(64).Nullable().Unique()
	})
}
