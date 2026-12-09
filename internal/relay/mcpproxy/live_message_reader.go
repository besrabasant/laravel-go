// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"errors"

	"app/internal/relay/replydelivery"
)

// errLiveBodyMissing means the message was not in the last inbox listing.
var errLiveBodyMissing = errors.New("message text is not in the last inbox listing")

// inboxLiveMessages is the [replydelivery.LiveMessageReader] adapter: the
// text comes from the watcher's latest secure inbox listing and the sender
// name from the local, owner-verified identity pin.
type inboxLiveMessages struct {
	listing   *inboxListing
	pins      groupRoster
	assigners workAssigners
}

// ReadLiveMessage attaches the text and, when the sender is pinned, its
// name. A missing pin only leaves the name empty; the core has already
// proven the sender and confirmed the conversation is direct with it.
func (reader inboxLiveMessages) ReadLiveMessage(ctx context.Context, message replydelivery.Message) (replydelivery.LiveMessage, error) {
	listed, found := reader.listing.message(message.ID)
	if !found {
		return replydelivery.LiveMessage{}, errLiveBodyMissing
	}
	live := replydelivery.LiveMessage{Message: message, Body: listed.body, SenderSession: listed.session,
		AssignsWork: reader.assigners.AssignsWork(message.Sender)}
	if pin, err := reader.pins.PinnedPeerIdentity(ctx, int64(message.Sender)); err == nil {
		live.SenderIdentity = pin.AgentName
	}
	return live, nil
}
