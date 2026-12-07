// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"errors"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay/replydelivery"
)

// relayInboxLookupLimit is the relay's maximum read_inbox page. A message
// beyond the first page cannot be acknowledged by a scoped turn; it stays
// pending and is retried, which fails safe.
const relayInboxLookupLimit = 100

// errMessageNotPending means the message is not in this agent's pending
// relay inbox, so its conversation cannot be confirmed.
var errMessageNotPending = errors.New("message is not pending in this agent's relay inbox")

// relayInboxLookup is the [messageConversationLookup] adapter. It calls the
// relay's own read_inbox, which only lists unacknowledged records: it
// decrypts nothing, applies no MLS state, and acknowledges nothing.
type relayInboxLookup struct {
	remote *mcp.ClientSession
}

// newRelayInboxLookup looks messages up through the bridge's relay session.
func newRelayInboxLookup(remote *mcp.ClientSession) relayInboxLookup {
	return relayInboxLookup{remote: remote}
}

// ConversationOf returns the conversation of a pending inbox message.
func (lookup relayInboxLookup) ConversationOf(ctx context.Context, messageID int64) (replydelivery.ConversationID, error) {
	result, err := lookup.remote.CallTool(ctx, &mcp.CallToolParams{Name: "read_inbox", Arguments: map[string]any{"limit": relayInboxLookupLimit}})
	if err != nil {
		return 0, fmt.Errorf("read relay inbox: %w", err)
	}
	if result.IsError {
		return 0, errors.New("relay refused the inbox read")
	}
	_, messages, err := decodeRelayReadResponse(result.StructuredContent)
	if err != nil {
		return 0, err
	}
	return pendingMessageConversation(messages, messageID)
}

// pendingMessageConversation finds the message in a raw relay listing.
func pendingMessageConversation(messages []any, messageID int64) (replydelivery.ConversationID, error) {
	for _, raw := range messages {
		message, _ := raw.(map[string]any)
		if id, ok := jsonInteger(message["id"]); ok && id == messageID {
			conversation, valid := jsonInteger(message["conversation_id"])
			if valid && conversation > 0 {
				return replydelivery.ConversationID(conversation), nil
			}
		}
	}
	return 0, errMessageNotPending
}
