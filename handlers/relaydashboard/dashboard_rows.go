// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relaydashboard

import "time"

type agentRow struct {
	ID        int64     `db:"id"`
	Name      string    `db:"name"`
	CreatedAt time.Time `db:"created_at"`
}

type countRow struct {
	AgentID int64 `db:"agent_id"`
	Count   int64 `db:"count"`
}

type conversationRow struct {
	ID   int64  `db:"id"`
	Name string `db:"name"`
	Kind string `db:"kind"`
}

type memberRow struct {
	ConversationID int64  `db:"conversation_id"`
	Name           string `db:"name"`
}

type messageRow struct {
	ID              int64     `db:"id"`
	ConversationID  int64     `db:"conversation_id"`
	SenderID        int64     `db:"sender_id"`
	Sender          string    `db:"sender"`
	Protocol        string    `db:"protocol"`
	CreatedAt       time.Time `db:"created_at"`
	SenderSessionID *int64    `db:"sender_session_id"`
}

type receiptRow struct {
	MessageID int64 `db:"message_id"`
	Pending   int64 `db:"pending"`
}

type messageRecipientRow struct {
	MessageID      int64      `db:"message_id"`
	ID             int64      `db:"id"`
	Name           string     `db:"name"`
	AcknowledgedAt *time.Time `db:"acknowledged_at"`
	SessionID      *int64     `db:"target_session_id"`
}

type inboxRow struct {
	RecipientID     int64     `db:"recipient_id"`
	ID              int64     `db:"id"`
	ConversationID  int64     `db:"conversation_id"`
	Sender          string    `db:"sender"`
	SenderSessionID *int64    `db:"sender_session_id"`
	TargetSessionID *int64    `db:"target_session_id"`
	CreatedAt       time.Time `db:"created_at"`
}
