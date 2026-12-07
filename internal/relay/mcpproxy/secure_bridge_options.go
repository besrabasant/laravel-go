// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"errors"

	"app/internal/relay/replydelivery"
)

// SecureBridgeOptions selects the optional host-side behaviour of a secure
// bridge. The zero value serves every relay tool with no watcher.
type SecureBridgeOptions struct {
	// Autonomous starts the background inbox watcher that runs reply turns.
	Autonomous bool
	// ReplyFromWorkingSession lets reply turns fork the working session the
	// user registered with the relay:agent:working-session commands. Off by
	// default; set only by the user through --reply-from-working-session.
	ReplyFromWorkingSession bool
	// OnlyConversation, when positive, limits this bridge to one relay
	// conversation: it lists only the five communication tools, refuses
	// reads, sends, and acknowledgements for any other conversation, and
	// filters read_inbox. Only a reply-turn child bridge may set it.
	OnlyConversation replydelivery.ConversationID
	// OnlyPeer is the sender the scoped reply turn answers. Required with
	// OnlyConversation: send_message is refused unless the local MLS group
	// is still exactly this agent and this peer.
	OnlyPeer replydelivery.PeerID
}

// validate rejects a conversation scope outside a reply-turn child. The
// scope narrows what a bridge can do, but accepting it only with the
// autonomous-child marker keeps it a watcher-internal contract rather than a
// user setting that could be mistaken for a security boundary on its own.
func (options SecureBridgeOptions) validate() error {
	if options.OnlyConversation < 0 || options.OnlyPeer < 0 {
		return errors.New("--" + OnlyConversationFlag + " and --" + OnlyPeerFlag + " must be positive IDs")
	}
	if (options.OnlyConversation > 0) != (options.OnlyPeer > 0) {
		return errors.New("--" + OnlyConversationFlag + " and --" + OnlyPeerFlag + " must be set together")
	}
	if options.OnlyConversation > 0 && !autonomousWorkerDisabled() {
		return errors.New("--" + OnlyConversationFlag + " is accepted only for reply-turn child bridges started by the relay watcher")
	}
	return nil
}
