// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpserver

import "app/internal/relay"

// emptyInput represents an MCP tool with no caller-supplied arguments.
type emptyInput struct{}

// agentsOutput is the response shape for listing provisioned agents.
type agentsOutput struct {
	Agents []relay.Agent `json:"agents"`
}

// conversationsOutput is the response shape for listing an agent's conversations.
type conversationsOutput struct {
	Conversations []relay.Conversation `json:"conversations"`
}

// createConversationInput contains the member and room details for a new conversation.
type createConversationInput struct {
	Kind     relay.ConversationKind `json:"kind" jsonschema:"Conversation kind: direct or room"`
	Name     string                 `json:"name,omitempty" jsonschema:"Required for a room"`
	AgentIDs []int64                `json:"agent_ids" jsonschema:"Other provisioned agents to include"`
}

// sendEncryptedMessageInput contains an opaque MLS envelope and its retry key.
type sendEncryptedMessageInput struct {
	ConversationID int64  `json:"conversation_id" jsonschema:"Conversation to send the encrypted message to"`
	IdempotencyKey string `json:"idempotency_key" jsonschema:"Stable key reused when retrying this send"`
	Ciphertext     string `json:"ciphertext" jsonschema:"Canonical base64 encoded MLS 1.0 application message; relay stores it without decoding"`
	// TargetSessionID routes the message to one session of the recipient.
	TargetSessionID int64 `json:"target_session_id,omitempty" jsonschema:"Optional session of the recipient that alone may claim this message; it stays pending while that session is offline"`
}

// removeMemberInput contains the MLS removal Commit and target member.
type removeMemberInput struct {
	ConversationID int64  `json:"conversation_id" jsonschema:"Conversation to update"`
	AgentID        int64  `json:"agent_id" jsonschema:"Member to remove from the MLS group"`
	IdempotencyKey string `json:"idempotency_key" jsonschema:"Stable key reused when retrying this removal"`
	Ciphertext     string `json:"ciphertext" jsonschema:"Canonical base64 encoded MLS Commit that removes the member"`
}

// publishKeyPackageInput carries an opaque signed MLS KeyPackage.
type publishKeyPackageInput struct {
	KeyPackage string `json:"key_package" jsonschema:"Canonical base64 encoded OpenMLS KeyPackage; the relay stores it without decoding"`
}

// consumeKeyPackageInput identifies a conversation, member, and idempotent package request.
type consumeKeyPackageInput struct {
	ConversationID int64  `json:"conversation_id" jsonschema:"Conversation shared with the target agent"`
	AgentID        int64  `json:"agent_id" jsonschema:"Member agent whose next one-time KeyPackage to retrieve"`
	RequestID      string `json:"request_id" jsonschema:"Stable 64-character request ID reused to recover the same consumed KeyPackage after a client crash"`
}

// inboxInput controls the maximum number of unacknowledged messages to return.
type inboxInput struct {
	Limit int `json:"limit,omitempty" jsonschema:"Maximum number of unacknowledged messages; defaults to 50 and is capped at 100"`
	// IDsOnly returns each message's routing fields without its body or
	// ciphertext, for pollers that only look for new messages.
	IDsOnly bool `json:"ids_only,omitempty" jsonschema:"Return only message IDs and routing fields, without bodies or ciphertext"`
}

// inboxOutput contains messages currently available to the authenticated agent.
type inboxOutput struct {
	Messages []relay.Message `json:"messages"`
}

// historyInput selects a page from a member's conversation history.
type historyInput struct {
	ConversationID int64 `json:"conversation_id" jsonschema:"Conversation whose message history to read"`
	BeforeID       int64 `json:"before_id,omitempty" jsonschema:"Exclusive message ID cursor from the previous page"`
	Limit          int   `json:"limit,omitempty" jsonschema:"Maximum messages; defaults to 50 and is capped at 100"`
}

// historyOutput contains one chronological page and its continuation cursor.
type historyOutput struct {
	Messages     []relay.Message `json:"messages"`
	HasMore      bool            `json:"has_more"`
	NextBeforeID int64           `json:"next_before_id,omitempty"`
}

// acknowledgeInput identifies a processed message to acknowledge.
type acknowledgeInput struct {
	MessageID int64 `json:"message_id" jsonschema:"Message ID to acknowledge after processing"`
}

// acknowledgeOutput reports whether the message acknowledgement succeeded.
type acknowledgeOutput struct {
	Acknowledged bool `json:"acknowledged"`
}
