// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"time"

	"app/internal/relay/livesession"
	"app/internal/relay/replydelivery"
)

// senderNameTimeout bounds a pin lookup made while journaling a turn.
const senderNameTimeout = 2 * time.Second

// journalSenderNames names a message's sender for the turn journal.
// Adapter: [pinnedSenderNames].
type journalSenderNames interface {
	SenderName(sender replydelivery.PeerID) string
}

// pinnedSenderNames reads the sender's locally pinned agent name. It returns
// a name only when it is safe to show as is, and an empty name when the
// sender is unknown, not pinned or its pin cannot be read.
type pinnedSenderNames struct {
	pins groupRoster
}

// SenderName returns the sender's safe pinned name, or "".
func (names pinnedSenderNames) SenderName(sender replydelivery.PeerID) string {
	if sender <= 0 || names.pins == nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), senderNameTimeout)
	defer cancel()
	pin, err := names.pins.PinnedPeerIdentity(ctx, int64(sender))
	if err != nil {
		return ""
	}
	return livesession.SafePeerName(pin.AgentName)
}
