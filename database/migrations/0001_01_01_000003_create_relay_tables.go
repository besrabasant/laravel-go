package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createRelayTables(ctx context.Context) error {
	if err := schema.Create(ctx, "relay_agents", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Unique()
		table.Timestamps()
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "relay_agent_tokens", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("agent_id").References("relay_agents").CascadeOnDelete()
		table.String("token_hash").Unique()
		table.Timestamp("revoked_at").Nullable()
		table.Timestamps()
		table.Index("agent_id", "revoked_at")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "relay_conversations", func(table *schema.Blueprint) {
		table.ID()
		table.String("kind")
		table.String("name")
		table.ForeignID("created_by").References("relay_agents").CascadeOnDelete()
		table.Timestamps()
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "relay_conversation_members", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("conversation_id").References("relay_conversations").CascadeOnDelete()
		table.ForeignID("agent_id").References("relay_agents").CascadeOnDelete()
		table.Timestamps()
		table.Unique("conversation_id", "agent_id")
		table.Index("agent_id", "conversation_id")
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "relay_messages", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("conversation_id").References("relay_conversations").CascadeOnDelete()
		table.ForeignID("sender_id").References("relay_agents").CascadeOnDelete()
		table.String("idempotency_key")
		table.Text("body")
		table.Timestamps()
		table.Unique("sender_id", "idempotency_key")
		table.Index("conversation_id", "id")
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "relay_message_receipts", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("message_id").References("relay_messages").CascadeOnDelete()
		table.ForeignID("recipient_id").References("relay_agents").CascadeOnDelete()
		table.Timestamp("acknowledged_at").Nullable()
		table.Timestamps()
		table.Unique("message_id", "recipient_id")
		// Named explicitly: the generated name is over the 64-character
		// identifier limit of MySQL and MariaDB.
		table.Index("recipient_id", "acknowledged_at", "message_id").Name("relay_receipts_recipient_ack_message_index")
	})
}
