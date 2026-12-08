// SPDX-License-Identifier: MIT
// Version: 1.0.0

package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createRelaySessions adds the per-session registry and the session routing
// columns: a message may name the session that sent it and the one session
// of its recipient that may claim it.
func createRelaySessions(ctx context.Context) error {
	err := schema.Create(ctx, "relay_sessions", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("agent_id").References("relay_agents").CascadeOnDelete()
		table.String("provider_key").Length(160)
		table.String("name").Length(80).Default("")
		table.String("client").Length(16).Default("")
		table.String("secret_hash").Length(64)
		table.Timestamp("last_seen_at").Nullable()
		table.Timestamp("revoked_at").Nullable()
		table.Timestamps()
		table.Unique("agent_id", "provider_key")
	})
	if err != nil {
		return err
	}
	return addSessionRouting(ctx)
}

// addSessionRouting adds the nullable session columns to messages and receipts.
func addSessionRouting(ctx context.Context) error {
	err := schema.Alter(ctx, "relay_messages", func(table *schema.Blueprint) {
		table.BigInteger("sender_session_id").Nullable()
		table.BigInteger("target_session_id").Nullable()
	})
	if err != nil {
		return err
	}
	return schema.Alter(ctx, "relay_message_receipts", func(table *schema.Blueprint) {
		table.BigInteger("target_session_id").Nullable()
	})
}
