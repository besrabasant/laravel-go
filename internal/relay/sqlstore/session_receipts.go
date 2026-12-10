// SPDX-License-Identifier: MIT
// Version: 1.0.0

package sqlstore

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/internal/relay"
)

// messageReceipts builds one receipt per recipient; the recipient owning
// the target session gets the target on its receipt.
func messageReceipts(ctx context.Context, messageID int64, recipients []int64, target *int64, createdAt time.Time) ([]db.Values, error) {
	targetAgent, err := sessionAgent(ctx, target)
	if err != nil {
		return nil, err
	}
	receipts := make([]db.Values, 0, len(recipients))
	for _, recipientID := range recipients {
		receipt := db.Values{"message_id": messageID, "recipient_id": recipientID, "created_at": createdAt, "updated_at": createdAt}
		if target != nil && recipientID == targetAgent {
			receipt["target_session_id"] = *target
		}
		receipts = append(receipts, receipt)
	}
	return receipts, nil
}

// sessionAgent returns the agent owning the session, or 0 for none.
func sessionAgent(ctx context.Context, session *int64) (int64, error) {
	if session == nil {
		return 0, nil
	}
	row, err := db.Table("relay_sessions").WhereEq("id", *session).First[sessionRow](ctx)
	return row.AgentID, mapNotFound(err)
}

// SessionInbox lists the agent's unacknowledged untargeted receipts and
// those targeted to sessionID.
func (*Store) SessionInbox(ctx context.Context, agentID, sessionID int64, limit int) ([]relay.Message, error) {
	messages, err := pendingReceipts(agentID, sessionID).
		Select("relay_messages.id as id", "relay_messages.conversation_id as conversation_id", "relay_messages.sender_id as sender_id",
			"relay_messages.idempotency_key as idempotency_key", "relay_messages.protocol_version as protocol_version",
			"relay_messages.created_at as created_at", "relay_messages.sender_session_id as sender_session_id",
			"relay_message_receipts.target_session_id as target_session_id").
		SelectRaw("COALESCE(relay_messages.body, '') as body, COALESCE(relay_messages.ciphertext, '') as ciphertext").
		OrderBy("relay_messages.id").Limit(limit).Get[relay.Message](ctx)
	if err != nil {
		return nil, fmt.Errorf("read relay session inbox: %w", err)
	}
	return messages, nil
}

// InboxIDs lists the same pending items as the inbox read for agentID and
// sessionID (0: agent-level, untargeted only), but only their routing
// fields: no body, ciphertext or idempotency key is read or returned.
func (*Store) InboxIDs(ctx context.Context, agentID, sessionID int64, limit int) ([]relay.Message, error) {
	messages, err := pendingReceipts(agentID, sessionID).
		Select("relay_messages.id as id", "relay_messages.conversation_id as conversation_id", "relay_messages.sender_id as sender_id",
			"relay_messages.created_at as created_at", "relay_messages.sender_session_id as sender_session_id",
			"relay_message_receipts.target_session_id as target_session_id").
		OrderBy("relay_messages.id").Limit(limit).Get[relay.Message](ctx)
	if err != nil {
		return nil, fmt.Errorf("list relay inbox IDs: %w", err)
	}
	return messages, nil
}

// pendingReceipts joins the agent's unacknowledged receipts to their
// messages: untargeted ones, and with a session those targeted to it.
func pendingReceipts(agentID, sessionID int64) *db.Query {
	query := db.Table("relay_message_receipts").
		Join("relay_messages", "relay_message_receipts.message_id", "=", "relay_messages.id").
		WhereEq("relay_message_receipts.recipient_id", agentID).
		WhereNull("relay_message_receipts.acknowledged_at")
	if sessionID == 0 {
		return query.WhereNull("relay_message_receipts.target_session_id")
	}
	return query.WhereRaw("(relay_message_receipts.target_session_id IS NULL OR relay_message_receipts.target_session_id = ?)", sessionID)
}

// AcknowledgeAsSession acknowledges an untargeted receipt or one targeted
// to sessionID; repeating it is safe, and a receipt for another session is
// refused.
func (*Store) AcknowledgeAsSession(ctx context.Context, messageID, agentID, sessionID int64) error {
	now := date.Now(ctx)
	updated, err := db.Table("relay_message_receipts").WhereEq("message_id", messageID).WhereEq("recipient_id", agentID).
		WhereNull("acknowledged_at").
		WhereRaw("(target_session_id IS NULL OR target_session_id = ?)", sessionID).
		Update(ctx, db.Values{"acknowledged_at": now, "updated_at": now})
	if err != nil || updated > 0 {
		return err
	}
	if err := refuseTargetedReceipt(ctx, messageID, agentID, sessionID); err != nil {
		return err
	}
	count, err := db.Table("relay_message_receipts").WhereEq("message_id", messageID).WhereEq("recipient_id", agentID).Count(ctx)
	if err == nil && count == 0 {
		return relay.ErrNotFound
	}
	return err
}

// refuseTargetedReceipt returns ErrForbidden when the agent's receipt for
// the message is targeted to a session other than sessionID (0: any).
func refuseTargetedReceipt(ctx context.Context, messageID, agentID, sessionID int64) error {
	count, err := db.Table("relay_message_receipts").WhereEq("message_id", messageID).WhereEq("recipient_id", agentID).
		WhereRaw("(target_session_id IS NOT NULL AND target_session_id <> ?)", sessionID).Count(ctx)
	if err != nil {
		return fmt.Errorf("check relay message receipt: %w", err)
	}
	if count > 0 {
		return fmt.Errorf("%w: the message is for another session of this agent", relay.ErrForbidden)
	}
	return nil
}

// sameOptionalID compares two optional IDs.
func sameOptionalID(left, right *int64) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}
