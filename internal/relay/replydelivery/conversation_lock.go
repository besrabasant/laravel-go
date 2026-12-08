// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import "log/slog"

// ConversationLease is a held per-conversation turn lock. Release must be
// called exactly once, when the attempt has been recorded.
type ConversationLease interface {
	Release() error
}

// ConversationTurnLock keeps two background turns for the same relay
// conversation from running at once, across every process of this
// installation. TryLockConversation never waits: acquired is false while
// another holder has the conversation. Adapter: an flock on
// <installation>.conversation-<id>.lock beside the watcher lock.
type ConversationTurnLock interface {
	TryLockConversation(conversation ConversationID) (lease ConversationLease, acquired bool, err error)
}

// noConversationLease is the lease used when no lock port is configured.
type noConversationLease struct{}

// Release does nothing.
func (noConversationLease) Release() error { return nil }

// lockConversation takes the conversation's turn lock before any retry slot
// is reserved, so a held lock skips the attempt and leaves the message due
// without spending a backoff step. A lock error is treated like a held lock:
// the turn waits for the next pass instead of risking an overlap.
func (delivery *ReplyDelivery) lockConversation(message Message) (ConversationLease, bool) {
	if delivery.ports.ConversationLocks == nil {
		return noConversationLease{}, true
	}
	lease, acquired, err := delivery.ports.ConversationLocks.TryLockConversation(message.ConversationID)
	if err != nil {
		slog.Warn("lock relay conversation for reply turn", "message_id", message.ID, "error", err)
		return nil, false
	}
	return lease, acquired
}

// releaseConversation releases a lease and logs a failure by message ID.
func releaseConversation(lease ConversationLease, message Message) {
	if err := lease.Release(); err != nil {
		slog.Warn("release relay conversation lock", "message_id", message.ID, "error", err)
	}
}
