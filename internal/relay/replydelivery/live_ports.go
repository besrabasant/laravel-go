// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import (
	"context"
	"errors"
	"time"
)

// DefaultLiveClaimTimeout is how long a message offered to the user's open
// session may stay unacknowledged before the core runs today's background
// turn for it (journal reason [LiveFallbackUnclaimed]).
const DefaultLiveClaimTimeout = 3 * time.Minute

// ErrNoLiveSession is returned by [LiveSessions] adapters when the user has
// not registered an open session for live delivery, or cleared it.
var ErrNoLiveSession = errors.New("no live session is registered")

// ErrLiveOfferNotSent marks a [LiveSessionNotifier] error that happened
// before any part of the offer could reach the open session, for example a
// failed dial. Only such errors let the core run the background turn at
// once ([LiveFallbackFailed]). Any other error means the offer may have been
// delivered, so the core treats it as offered and keeps the claim window:
// a late push answered in the open session must not race a background turn.
var ErrLiveOfferNotSent = errors.New("live offer was not sent")

// ErrLiveSessionUnavailable marks a notifier error for a registered session
// whose channel cannot take pushes at all; nothing was sent
// ([LiveFallbackUnavailable]).
var ErrLiveSessionUnavailable = errors.New("live session channel is unavailable")

// ErrLiveSessionUnprotected marks a notifier error for a registered session
// that runs its actions without the user's approval, or whose approval
// setting could not be confirmed; nothing was sent
// ([LiveFallbackUnprotected]).
var ErrLiveSessionUnprotected = errors.New("live session runs without user approvals")

// LiveSessionNotifier offers one relay message to the user's open
// interactive session (Claude Code channel, Codex app-server thread, or a
// desktop notification). It is consumer-defined and deliberately small: the
// core neither knows nor cares which provider is behind it.
//
// [LiveOffered] means the message was handed to the session; providers give
// no delivery acknowledgement, so the core still waits for the relay
// acknowledgement and falls back after the claim timeout. [LiveDeclined]
// means no session could take it now, and [LiveNotifiedOnly] that only the
// user was notified. [LiveOfferedUnprotected] is [LiveOffered] into a
// session without approvals, allowed only by the user's allow-list. An error wrapping [ErrLiveOfferNotSent],
// [ErrLiveSessionUnavailable], or [ErrLiveSessionUnprotected] is treated
// like a decline; any other error is
// treated as a possible delivery.
// Adapters must never write message text to logs or local records.
type LiveSessionNotifier interface {
	Offer(ctx context.Context, message LiveMessage) (LiveOffer, error)
}

// LiveSessions reports the user's live-session registration: which peers
// may push into the open session. It returns [ErrNoLiveSession] when none is
// registered; any other error means the registration is unusable. Adapter:
// an owner-only file beside the watcher lock, written only by the
// relay:agent:live-session console commands, never by an MCP tool.
type LiveSessions interface {
	CurrentLiveSession() (LiveSession, error)
}

// LiveMessageReader supplies the decrypted text and sender identity of a
// pending message, only at the moment it is offered. Adapter: the bridge's
// last secure inbox listing plus the sender's local identity pin.
type LiveMessageReader interface {
	ReadLiveMessage(ctx context.Context, message Message) (LiveMessage, error)
}

// LiveDeliveryPorts groups the ports of the opt-in live-session delivery.
// A nil *LiveDeliveryPorts in [ReplyDeliveryPorts] keeps today's behaviour:
// every message goes straight to a background turn.
type LiveDeliveryPorts struct {
	Sessions LiveSessions
	Reader   LiveMessageReader
	Notifier LiveSessionNotifier
	// ClaimTimeout is how long an offered message may stay unacknowledged;
	// zero selects [DefaultLiveClaimTimeout].
	ClaimTimeout time.Duration
}

// claimTimeout returns the configured timeout or the default.
func (ports *LiveDeliveryPorts) claimTimeout() time.Duration {
	if ports.ClaimTimeout <= 0 {
		return DefaultLiveClaimTimeout
	}
	return ports.ClaimTimeout
}
