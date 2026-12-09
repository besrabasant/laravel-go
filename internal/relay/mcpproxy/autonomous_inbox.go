// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay/replydelivery"
)

// decryptedMLSProtocol marks inbox items the bridge decrypted locally; only
// these may start a reply turn.
const decryptedMLSProtocol = "mls-v1-decrypted"

// autonomousMessage carries the identifiers and security protocol needed to
// wake a client. Body is decoded only so live-session delivery can push it,
// and the MLS sender only to prove the sender of forks and pushes; both stay
// in memory and never reach the core's [replydelivery.Message].
type autonomousMessage struct {
	ID             int64  `json:"id"`                // Relay delivery ID used for deduplication.
	ConversationID int64  `json:"conversation_id"`   // Secure conversation context for the agent turn.
	SenderID       int64  `json:"sender_id"`         // Relay agent that sent it; selects fork eligibility.
	Protocol       string `json:"protocol_version"`  // Prevents dispatching plaintext or lifecycle events.
	Body           string `json:"body"`              // Decrypted text; used only for live pushes.
	SenderSession  string `json:"sender_session"`    // Claimed session label, safe to show; may be empty.
	TargetSession  int64  `json:"target_session_id"` // The one session of this agent that may claim it; 0 for any.
	// SenderIdentity and SenderFingerprint are the MLS-proven sender, set
	// by this bridge's decryption (never by the relay); empty when unknown.
	SenderIdentity    string `json:"mls_sender_identity"`
	SenderFingerprint string `json:"mls_sender_fingerprint"`
}

// secureRelayInbox is the [replydelivery.RelayInbox] adapter over the
// bridge's own secure read_inbox tool, so MLS updates are applied exactly as
// for the interactive agent.
type secureRelayInbox struct {
	session *mcp.ClientSession
	// listing keeps the last listing's MLS senders (and, for live pushes,
	// text); nil unless forks or live-session delivery are enabled.
	listing *inboxListing
}

// newSecureRelayInbox wraps the watcher's in-process MCP client session.
func newSecureRelayInbox(session *mcp.ClientSession, listing *inboxListing) secureRelayInbox {
	return secureRelayInbox{session: session, listing: listing}
}

// PendingMessages reads the inbox and returns identifier-only messages. An
// unreadable or undecodable result is an error, never an empty inbox, so a
// failed read cannot be mistaken for an acknowledgement.
func (inbox secureRelayInbox) PendingMessages(ctx context.Context) ([]replydelivery.Message, error) {
	result, err := inbox.session.CallTool(ctx, &mcp.CallToolParams{Name: "read_inbox", Arguments: map[string]any{}})
	if err != nil {
		return nil, fmt.Errorf("read secure relay inbox: %w", err)
	}
	if result == nil || result.IsError {
		return nil, errors.New("secure inbox tool returned an error")
	}
	messages, err := autonomousMessages(result)
	inbox.listing.remember(messages)
	return replyMessages(messages), err
}

// autonomousMessages extracts message metadata from the secure inbox result.
func autonomousMessages(result *mcp.CallToolResult) ([]autonomousMessage, error) {
	encoded, err := json.Marshal(result.StructuredContent)
	if err != nil {
		return nil, fmt.Errorf("encode secure inbox result: %w", err)
	}
	var output struct {
		Messages []autonomousMessage `json:"messages"`
	}
	if err := json.Unmarshal(encoded, &output); err != nil {
		return nil, fmt.Errorf("decode secure inbox result: %w", err)
	}
	return output.Messages, nil
}

// replyMessages maps inbox metadata to core messages, marking only locally
// decrypted application messages as replyable.
func replyMessages(messages []autonomousMessage) []replydelivery.Message {
	converted := make([]replydelivery.Message, 0, len(messages))
	for _, message := range messages {
		converted = append(converted, replydelivery.Message{
			ID:             replydelivery.MessageID(message.ID),
			ConversationID: replydelivery.ConversationID(message.ConversationID),
			Sender:         replydelivery.PeerID(message.SenderID),
			Replyable:      message.Protocol == decryptedMLSProtocol,
			ForSession:     message.TargetSession != 0,
		})
	}
	return converted
}
