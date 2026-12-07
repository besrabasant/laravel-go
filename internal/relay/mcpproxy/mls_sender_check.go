// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"errors"
	"strings"

	"app/internal/relay"
	"app/internal/relay/replydelivery"
)

// errSenderNotListed means the message was not in the last inbox listing.
var errSenderNotListed = errors.New("message is not in the last inbox listing")

// mlsSenderCheck is the [replydelivery.SenderAuthentication] adapter. It
// compares the sender proven by the message's MLS signature with the local,
// owner-verified pin for the relay's sender_id: the credential must be a
// valid `<client>:<name>` whose name is the pinned name, signed with the
// pinned current key. A missing proof, pin, or listing entry is unproven.
type mlsSenderCheck struct {
	listing *inboxListing
	pins    groupRoster
}

// IsAuthenticatedSender reports whether the message's MLS sender is the
// pinned identity of message.Sender.
func (check mlsSenderCheck) IsAuthenticatedSender(ctx context.Context, message replydelivery.Message) (bool, error) {
	listed, found := check.listing.message(message.ID)
	if !found {
		return false, errSenderNotListed
	}
	if !listed.sender.Proven() {
		return false, nil
	}
	pin, err := check.pins.PinnedPeerIdentity(ctx, int64(message.Sender))
	if err != nil {
		return false, err
	}
	return senderMatchesPin(listed.sender, pin), nil
}

// senderMatchesPin accepts only the pinned name under a known client and
// the pinned current signing-key fingerprint.
//
// Example: {"codex:alice", "ab12…"} matches the pin {"alice", "ab12…"};
// {"codex:mallory", "ab12…"} or another key does not.
func senderMatchesPin(sender MLSSender, pin PinnedPeerIdentity) bool {
	client, name, found := strings.Cut(sender.Identity, ":")
	return found && relay.AgentClient(client).Valid() && pin.AgentName != "" && name == pin.AgentName &&
		pin.CurrentFingerprint != "" && sender.Fingerprint == pin.CurrentFingerprint
}
