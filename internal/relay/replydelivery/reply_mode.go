// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

// ReplyMode names how a reply turn ran. The values are persisted in the turn
// journal, so they are stable wire strings; never reuse or rename one.
type ReplyMode string

const (
	// ReplyModeFresh is the per-conversation background turn: a provider
	// thread that knows only the relay conversation, never the agent's own
	// working session.
	ReplyModeFresh ReplyMode = "fresh"
	// ReplyModeForked is a turn started as a fork of the agent's registered
	// working session, so it sees that session's context without writing
	// into it.
	ReplyModeForked ReplyMode = "forked"
	// ReplyModeLive marks a journal entry for a message pushed into the
	// user's open interactive session instead of a background turn.
	ReplyModeLive ReplyMode = "live"
	// ReplyModeFull means a full background turn ran: the agent in its
	// working directory with its normal tools and a scoped relay bridge.
	ReplyModeFull ReplyMode = "full"
)

// Valid reports whether the mode is a known wire value. The empty value is
// accepted for journal entries written before reply modes existed.
func (mode ReplyMode) Valid() bool {
	switch mode {
	case "", ReplyModeFresh, ReplyModeForked, ReplyModeLive, ReplyModeFull:
		return true
	}
	return false
}

// FallbackReason explains why a fresh turn ran although replying from the
// working session is enabled. It is a stable wire value in the turn journal
// and never carries message text, session IDs, or paths.
type FallbackReason string

const (
	// FallbackNone marks a turn that did not fall back: either a fork ran,
	// or working-session replies are disabled and fresh is the normal mode.
	FallbackNone FallbackReason = ""
	// FallbackNoRegistration means no working session is registered.
	FallbackNoRegistration FallbackReason = "no_registration"
	// FallbackRegistrationInvalid means the stored registration could not be
	// read or failed validation, for example after tampering or because its
	// directory now resolves through a different symlink target.
	FallbackRegistrationInvalid FallbackReason = "registration_invalid"
	// FallbackDirectoryMissing means the registered directory no longer
	// exists or is no longer a directory.
	FallbackDirectoryMissing FallbackReason = "directory_missing"
	// FallbackForkUnsupported means the provider has no fork adapter: its CLI
	// cannot fork (Antigravity) or its fork turns are not yet locked down
	// enough to run (Codex).
	FallbackForkUnsupported FallbackReason = "fork_unsupported"
	// FallbackForkNotStarted means the fork process ended before its session
	// started, for example because the provider does not know the session.
	FallbackForkNotStarted FallbackReason = "fork_not_started"
	// FallbackPeerNotAllowed means the sender is not one of the peers the
	// user named when registering the working session.
	FallbackPeerNotAllowed FallbackReason = "peer_not_allowed"
	// FallbackRateLimited means the sender already received
	// [MaxForkedTurnsPerPeerPerHour] forked turns in the last hour.
	FallbackRateLimited FallbackReason = "rate_limited"
	// FallbackConversationNotDirect means the local MLS group is not
	// exactly this agent and the sender, or its roster could not be read.
	FallbackConversationNotDirect FallbackReason = "conversation_not_direct"
	// FallbackSenderUnverified means the message's MLS signature does not
	// prove it came from the pinned identity of the relay's sender_id, or
	// the proof is unavailable (for example an older crypto helper).
	FallbackSenderUnverified FallbackReason = "sender_unverified"
)

// Valid reports whether the reason is a known wire value.
func (reason FallbackReason) Valid() bool {
	switch reason {
	case FallbackNone, FallbackNoRegistration, FallbackRegistrationInvalid, FallbackDirectoryMissing,
		FallbackForkUnsupported, FallbackForkNotStarted, FallbackPeerNotAllowed, FallbackRateLimited,
		FallbackConversationNotDirect, FallbackSenderUnverified:
		return true
	}
	return false
}
