// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Package replydelivery decides when an agent host starts a background reply
// turn for a relay message and what happens after the turn ends.
//
// The package is the core of the reply-delivery hexagon: it holds no process,
// file, MCP, or CLI code. Everything it needs from the outside world arrives
// through the driven ports in ports.go (inbox, reachability, turn launcher,
// delivery state, turn journal, clock). The watcher in the MCP bridge drives
// it by calling [ReplyDelivery.DeliverPending] after each Socket.IO wake or
// inbox poll.
//
// The core never acknowledges a message itself. A message counts as handled
// only when the provider turn acknowledged it through its own relay tools.
package replydelivery

// MessageID is the relay's durable delivery ID for one inbox item.
type MessageID int64

// ConversationID identifies the secure conversation a message belongs to.
type ConversationID int64

// Message is the identifier-only view of one pending inbox item. It never
// carries message text: a reply turn reads the text itself through its relay
// tools, so plaintext stays out of process arguments and local records.
type Message struct {
	// ID is the relay delivery ID; it keys retry state and the journal.
	ID MessageID
	// ConversationID tells the reply turn where to read and answer.
	ConversationID ConversationID
	// Sender is the relay agent that sent the message, or zero when the
	// inbox did not report one; it decides whether a fork may answer.
	Sender PeerID
	// Replyable is true only for application messages the bridge decrypted
	// locally. MLS lifecycle items and legacy plaintext stay pending in the
	// inbox but must never start a model turn.
	Replyable bool
	// ForSession is true when the relay routed the message to this bridge's
	// own session: only that open session may answer it, so it may be
	// offered live but never starts a background turn (which has no
	// session and could not read it). It stays pending until the session
	// takes it.
	ForSession bool
}

// eligibleForTurn rejects lifecycle items and malformed identifiers.
func (message Message) eligibleForTurn() bool {
	return message.Replyable && message.ID > 0 && message.ConversationID > 0
}

// pendingIn reports whether the message is still in a pending inbox listing,
// which after a turn means the provider left it unacknowledged.
func (message Message) pendingIn(pending []Message) bool {
	for _, candidate := range pending {
		if candidate.ID == message.ID {
			return true
		}
	}
	return false
}
