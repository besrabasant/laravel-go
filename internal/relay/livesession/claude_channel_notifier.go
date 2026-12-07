// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"context"
	"fmt"
	"strconv"

	"app/internal/relay/replydelivery"
)

// ClaudeChannelMethod is the JSON-RPC notification Claude Code reads from a
// stdio MCP server that declared the experimental "claude/channel"
// capability. The session must have been started with
// `--dangerously-load-development-channels server:agent-relay`.
const ClaudeChannelMethod = "notifications/claude/channel"

// NotificationWriter sends one JSON-RPC notification to the MCP client on
// the other end of the bridge's stdio connection. Adapter: [ChannelTransport].
type NotificationWriter interface {
	Notify(ctx context.Context, method string, params any) error
}

// claudeChannelParams is the channel notification body. Meta keys must match
// ^[a-zA-Z_][a-zA-Z0-9_]*$ and values are strings; Claude shows them with the
// content.
//
// Example:
//
//	{"content":"Agent Relay message 41 from alice (agent 12) ...","meta":
//	 {"message_id":"41","conversation_id":"9","sender":"alice (agent 12)"}}
type claudeChannelParams struct {
	Content string            `json:"content"`
	Meta    map[string]string `json:"meta"`
}

// ClaudeChannelNotifier pushes a relay message into the Claude Code session
// that runs this bridge, as a channel notification on its stdio connection.
// Claude gives no delivery acknowledgement, so a written notification counts
// as offered; the reply-delivery core still waits for the relay
// acknowledgement. It never declares or uses "claude/channel/permission":
// a peer must never be able to answer tool-permission prompts.
type ClaudeChannelNotifier struct {
	writer NotificationWriter
}

// NewClaudeChannelNotifier writes channel notifications through writer.
func NewClaudeChannelNotifier(writer NotificationWriter) ClaudeChannelNotifier {
	return ClaudeChannelNotifier{writer: writer}
}

// Offer writes the framed message. A failure before the write, such as a
// session that has not connected yet, is marked as not sent so the core
// falls back at once; a failed write may have reached the session.
func (notifier ClaudeChannelNotifier) Offer(ctx context.Context, message replydelivery.LiveMessage) (replydelivery.LiveOffer, error) {
	nonce, err := NewFrameNonce()
	if err != nil {
		return replydelivery.LiveDeclined, fmt.Errorf("%w: %w", replydelivery.ErrLiveOfferNotSent, err)
	}
	if err := notifier.writer.Notify(ctx, ClaudeChannelMethod, claudeChannelBody(message, nonce)); err != nil {
		return replydelivery.LiveDeclined, fmt.Errorf("write Claude channel notification: %w", err)
	}
	return replydelivery.LiveOffered, nil
}

// claudeChannelBody builds the notification params for one message. Meta
// values are IDs and the safe sender label only.
func claudeChannelBody(message replydelivery.LiveMessage, nonce FrameNonce) claudeChannelParams {
	return claudeChannelParams{Content: FramePeerText(message, nonce), Meta: map[string]string{
		"message_id":      strconv.FormatInt(int64(message.Message.ID), 10),
		"conversation_id": strconv.FormatInt(int64(message.Message.ConversationID), 10),
		"sender":          peerLabel(message),
	}}
}
