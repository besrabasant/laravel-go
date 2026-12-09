// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relay

import (
	"fmt"
	"strings"
	"time"
)

type ConversationKind string

const (
	DirectConversation ConversationKind = "direct"
	RoomConversation   ConversationKind = "room"
)

type AgentClient string

const (
	ClientCodex       AgentClient = "codex"
	ClientClaude      AgentClient = "claude"
	ClientAntigravity AgentClient = "antigravity"
)

func (client AgentClient) Valid() bool {
	switch client {
	case ClientCodex, ClientClaude, ClientAntigravity:
		return true
	default:
		return false
	}
}

func ParseAgentClient(value string) (AgentClient, error) {
	client := AgentClient(strings.ToLower(strings.TrimSpace(value)))
	if !client.Valid() {
		return "", fmt.Errorf("%w: client must be codex, claude, or antigravity", ErrInvalid)
	}
	return client, nil
}

type Agent struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

type IssuedToken struct {
	ID      int64  `json:"id"`
	AgentID int64  `json:"agent_id"`
	Secret  string `json:"secret"`
}

type AgentToken struct {
	ID        int64      `json:"id"`
	AgentID   int64      `json:"agent_id"`
	CreatedAt time.Time  `json:"created_at"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
}

type Conversation struct {
	ID        int64            `json:"id"`
	Kind      ConversationKind `json:"kind"`
	Name      string           `json:"name,omitempty"`
	CreatedBy int64            `json:"created_by"`
	CreatedAt time.Time        `json:"created_at"`
}

type Message struct {
	ID              int64     `json:"id"`
	ConversationID  int64     `json:"conversation_id"`
	SenderID        int64     `json:"sender_id"`
	IdempotencyKey  string    `json:"idempotency_key"`
	ProtocolVersion string    `json:"protocol_version"`
	Body            string    `json:"body,omitempty"`
	Ciphertext      string    `json:"ciphertext,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	// SenderSessionID is the registered session that sent the message, when
	// the sender's bridge proved one.
	SenderSessionID *int64 `json:"sender_session_id,omitempty"`
	// TargetSessionID is the one recipient session that may claim it; nil
	// for a message any session of the recipient may handle.
	TargetSessionID *int64 `json:"target_session_id,omitempty"`
}

type MLSKeyPackage struct {
	ID                   int64      `json:"id"`
	AgentID              int64      `json:"agent_id"`
	KeyPackage           string     `json:"key_package"`
	ExpiresAt            time.Time  `json:"expires_at"`
	CreatedAt            time.Time  `json:"created_at"`
	ConsumedAt           *time.Time `json:"-"`
	ConsumedBy           *int64     `json:"-" db:"consumed_by"`
	ConsumedConversation *int64     `json:"-" db:"consumed_conversation_id"`
	ConsumptionRequestID *string    `json:"-" db:"consumption_request_id"`
}

const (
	PlaintextProtocol = "plaintext"
	MLSProtocolV1     = "mls-v1"
)
