package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createRelayMembershipRemovals(ctx context.Context) error {
	return schema.Create(ctx, "relay_membership_removals", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("conversation_id").References("relay_conversations").CascadeOnDelete()
		table.ForeignID("sender_id").References("relay_agents").CascadeOnDelete()
		table.ForeignID("target_agent_id").References("relay_agents").CascadeOnDelete()
		table.ForeignID("message_id").References("relay_messages").CascadeOnDelete()
		table.String("idempotency_key")
		table.Timestamps()
		table.Unique("sender_id", "idempotency_key")
		table.Unique("message_id")
	})
}
