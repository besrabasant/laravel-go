// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"errors"
	"runtime"
	"time"

	"app/internal/relay/bridgeupgrade"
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
	// LiveSessionDelivery offers each message to the open session the user
	// registered with relay:agent:live-session:register before any
	// background turn. Off by default; set only through
	// --live-session-delivery, and refused in reply-turn child bridges.
	LiveSessionDelivery bool
	// LivePeers, set only through repeated --live-session-peer arguments,
	// makes the bridge register its own open session for live delivery when
	// it starts, with exactly these peers, and clear that registration when
	// it stops. Empty leaves registration to the console command.
	LivePeers replydelivery.PeerAllowlist
	// LiveClaimTimeout is how long an offered message may stay
	// unacknowledged before the background turn; zero means the default.
	LiveClaimTimeout time.Duration
	// InboxPollConnected is the longest wait between inbox polls while the
	// relay's Socket.IO wake events arrive; zero means
	// [DefaultInboxPollConnected]. Set through --inbox-poll-connected.
	InboxPollConnected time.Duration
	// InboxPollDisconnected is the wait while they do not; zero means
	// [DefaultInboxPollDisconnected]. Set through --inbox-poll-disconnected.
	InboxPollDisconnected time.Duration
	// TestRateLimits raises the per-peer hourly delivery budgets from 10 to
	// [replydelivery.TestRateLimitPerPeerPerHour] for testing; set only
	// through --test-rate-limits.
	TestRateLimits bool
	// OnlyConversation, when positive, limits this bridge to one relay
	// conversation: it lists only the five communication tools, refuses
	// reads, sends, and acknowledgements for any other conversation, and
	// filters read_inbox. Only a reply-turn child bridge may set it.
	OnlyConversation replydelivery.ConversationID
	// OnlyPeer is the sender the scoped reply turn answers. Required with
	// OnlyConversation: send_message is refused unless the local MLS group
	// is still exactly this agent and this peer.
	OnlyPeer replydelivery.PeerID
	// resume is the MCP session an earlier image of this process saved when
	// it replaced itself with a newly installed binary; nil for a fresh
	// start. Set by [RunSecure] only.
	resume *bridgeupgrade.ResumeState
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
	return errors.Join(options.validateLiveDelivery(), options.validatePollIntervals())
}

// validateLiveDelivery refuses live delivery where it must not run: in a
// reply-turn child, whose stdio parent is a background turn and never the
// user's session, and on Windows, where the owner-only Unix sockets the
// pushes travel over cannot be verified.
func (options SecureBridgeOptions) validateLiveDelivery() error {
	switch {
	case !options.LiveSessionDelivery && len(options.LivePeers) > 0:
		return errors.New("--live-session-peer needs --live-session-delivery")
	case !options.LiveSessionDelivery:
		return nil
	case autonomousWorkerDisabled():
		return errors.New("--live-session-delivery is refused in reply-turn child bridges")
	case runtime.GOOS == "windows":
		return errors.New("--live-session-delivery is not available on Windows")
	case options.LiveClaimTimeout < 0:
		return errors.New("--live-session-claim-timeout must not be negative")
	}
	return nil
}

// validatePollIntervals refuses negative poll intervals; zero selects the
// default.
func (options SecureBridgeOptions) validatePollIntervals() error {
	if options.InboxPollConnected < 0 || options.InboxPollDisconnected < 0 {
		return errors.New("--inbox-poll-connected and --inbox-poll-disconnected must not be negative")
	}
	return nil
}
