// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"strings"

	"app/internal/relay"
	"app/internal/relay/replydelivery"
)

// groupRoster is what the direct-conversation check needs from the local MLS
// helper: a conversation's group members and a peer's pinned name. Adapter:
// [CryptoHelper].
type groupRoster interface {
	GroupMembers(ctx context.Context, conversationID int64) ([]string, error)
	PinnedPeerIdentity(ctx context.Context, agentID int64) (PinnedPeerIdentity, error)
}

// localDirectConversation is the [replydelivery.ConversationMembership]
// adapter. It trusts only local, authenticated state: the MLS group roster
// and the owner-verified pin that maps the relay agent ID to its name. The
// relay's membership listing is never consulted.
type localDirectConversation struct {
	roster       groupRoster
	selfIdentity string // This installation's MLS credential, `<client>:<agent name>`.
}

// newLocalDirectConversation checks rosters against this installation's
// own credential identity.
func newLocalDirectConversation(roster groupRoster, selfIdentity string) localDirectConversation {
	return localDirectConversation{roster: roster, selfIdentity: selfIdentity}
}

// IsDirectWith reports whether the conversation's group is exactly this
// agent and the peer. A missing group or pin is an error, never "direct".
func (check localDirectConversation) IsDirectWith(ctx context.Context, conversation replydelivery.ConversationID, peer replydelivery.PeerID) (bool, error) {
	members, err := check.roster.GroupMembers(ctx, int64(conversation))
	if err != nil {
		return false, err
	}
	pin, err := check.roster.PinnedPeerIdentity(ctx, int64(peer))
	if err != nil {
		return false, err
	}
	return isDirectRoster(members, check.selfIdentity, pin.AgentName), nil
}

// isDirectRoster accepts exactly two members: this installation and one
// valid `<client>:<name>` credential whose name is the peer's pinned name.
//
// Example: ["claude:me", "codex:alice"] is direct with the peer pinned as
// "alice"; a third member, or "codex:bob", is not.
func isDirectRoster(members []string, selfIdentity, peerName string) bool {
	if len(members) != 2 || selfIdentity == "" || peerName == "" {
		return false
	}
	var other string
	switch selfIdentity {
	case members[0]:
		other = members[1]
	case members[1]:
		other = members[0]
	default:
		return false
	}
	client, name, found := strings.Cut(other, ":")
	return other != selfIdentity && found && relay.AgentClient(client).Valid() && name == peerName
}
