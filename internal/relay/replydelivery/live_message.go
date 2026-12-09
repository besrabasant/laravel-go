// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import "time"

// LiveMessage is one relay message as offered to the user's open session.
// Unlike [Message] it carries the decrypted body, because the user chose to
// have the full text pushed. It lives only in memory for the duration of one
// offer: the core never stores, journals, or logs it, and adapters must not
// either. The body is untrusted peer input.
type LiveMessage struct {
	// Message identifies the inbox item (delivery ID, conversation, sender).
	Message Message
	// SenderIdentity is the sender's locally pinned agent name, or empty when
	// no pin exists; it labels the push and is never used for authorization.
	// Adapters show it only when it is a safe label (see the livesession
	// package) and only inside the untrusted part of a push.
	SenderIdentity string
	// SenderSession is the session label the sender claims, already checked
	// to be safe to show; empty when the message carries none.
	SenderSession string
	// Body is the decrypted message text.
	Body string
	// AssignsWork is true when the user named the sender as a peer that
	// assigns work to this agent, so the push asks the session to carry the
	// request out within the user's rules. It is set from the user's own
	// settings, never from the message.
	AssignsWork bool
}

// LiveSession is the user's registration of an open interactive session for
// live pushes, as the core sees it: only the peers allowed to push. Provider
// targets (session or thread IDs, sockets) are adapter details.
type LiveSession struct {
	// AllowedPeers are the only senders whose messages are pushed.
	AllowedPeers PeerAllowlist
	// RegisteredAt is when the user registered the session.
	RegisteredAt time.Time
}

// LiveOffer is a [LiveSessionNotifier]'s answer to one offer.
type LiveOffer int

const (
	// LiveDeclined means no open session took the message; the core runs
	// the background turn immediately.
	LiveDeclined LiveOffer = iota
	// LiveOffered means the message was written to the open session; the
	// core waits for the acknowledgement until the claim timeout.
	LiveOffered
	// LiveNotifiedOnly means the user was only notified (desktop) and no
	// open session can claim the message; the core runs the background turn
	// immediately (journal reason [LiveFallbackNotifiedOnly]).
	LiveNotifiedOnly
	// LiveOfferedUnprotected means the message was handed to a session
	// that runs without user approvals, under the user's allow-list for
	// such sessions, with the untrusted-peer notice in front of it. The core
	// treats it like [LiveOffered] and journals
	// [OutcomeLiveOfferedUnprotected].
	LiveOfferedUnprotected
)
