package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addProtocolVersionAndCiphertextToRelayMessages(ctx context.Context) error {
	return schema.Alter(ctx, "relay_messages", func(table *schema.Blueprint) {
		table.String("protocol_version").Length(16).Default("plaintext")
		table.Text("ciphertext").Nullable()
	})
}
