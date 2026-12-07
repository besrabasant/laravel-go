// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import "context"

// ConversationMembership tells the core whether a conversation is direct
// between this agent and one peer: its group has exactly two members, this
// agent and that peer. Adapters must answer from the local MLS group roster,
// never from the relay's membership listing, and must return an error when
// the roster or the peer's identity cannot be read; the core then runs a
// fresh turn. Adapter: the local MLS helper's group roster and peer pins.
type ConversationMembership interface {
	IsDirectWith(ctx context.Context, conversation ConversationID, peer PeerID) (bool, error)
}
