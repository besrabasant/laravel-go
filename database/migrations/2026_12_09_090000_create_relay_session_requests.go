// SPDX-License-Identifier: MIT
// Version: 1.0.0

package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createRelaySessionRequests adds the record that binds a question one
// session asked another session's user to the one answer it received. The
// question and answer themselves are encrypted messages.
func createRelaySessionRequests(ctx context.Context) error {
	return schema.Create(ctx, "relay_session_requests", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("conversation_id")
		table.BigInteger("executor_agent_id")
		table.BigInteger("executor_session_id")
		table.BigInteger("requester_agent_id")
		table.BigInteger("requester_session_id")
		table.String("correlation_id").Length(128)
		table.BigInteger("question_message_id")
		table.BigInteger("answer_message_id").Nullable()
		table.String("status").Length(16)
		table.Timestamp("answered_at").Nullable()
		table.Timestamp("expires_at").Nullable()
		table.Timestamps()
		table.Unique("question_message_id")
		table.Unique("executor_agent_id", "correlation_id")
	})
}
