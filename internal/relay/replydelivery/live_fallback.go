// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

// LiveFallbackReason explains why a background turn ran although live-session
// delivery is enabled. It is a stable wire value in the turn journal and the
// retry state; it never carries message text, session IDs, or paths.
type LiveFallbackReason string

const (
	// LiveFallbackNone marks a turn with live delivery disabled.
	LiveFallbackNone LiveFallbackReason = ""
	// LiveFallbackNotRegistered means no open session is registered.
	LiveFallbackNotRegistered LiveFallbackReason = "live_not_registered"
	// LiveFallbackRegistrationInvalid means the registration is unreadable
	// or failed validation.
	LiveFallbackRegistrationInvalid LiveFallbackReason = "live_registration_invalid"
	// LiveFallbackPeerNotAllowed means the sender is not one of the peers
	// named at registration.
	LiveFallbackPeerNotAllowed LiveFallbackReason = "live_peer_not_allowed"
	// LiveFallbackConversationNotDirect means the local MLS group is not
	// exactly this agent and the sender, or its roster could not be read.
	LiveFallbackConversationNotDirect LiveFallbackReason = "live_conversation_not_direct"
	// LiveFallbackRateLimited means the sender used its
	// [MaxLiveOffersPerPeerPerHour] budget.
	LiveFallbackRateLimited LiveFallbackReason = "live_rate_limited"
	// LiveFallbackDeclined means the notifier found no open session to take
	// the message, for example because the registered session is closed.
	LiveFallbackDeclined LiveFallbackReason = "live_declined"
	// LiveFallbackFailed means reading the message or offering it failed.
	LiveFallbackFailed LiveFallbackReason = "live_failed"
	// LiveFallbackUnclaimed means the message was offered but was still
	// unacknowledged when its claim timeout passed.
	LiveFallbackUnclaimed LiveFallbackReason = "live_unclaimed"
	// LiveFallbackSenderUnverified means the message's MLS signature does
	// not prove it came from the pinned identity of its sender, or the proof
	// is unavailable.
	LiveFallbackSenderUnverified LiveFallbackReason = "live_sender_unverified"
	// LiveFallbackPreviouslyParked means a background turn already ran for
	// the message (or it is waiting on the retry backoff), so it is not
	// pushed into the open session afterwards.
	LiveFallbackPreviouslyParked LiveFallbackReason = "live_previously_parked"
	// LiveFallbackUnavailable means the registered session's channel cannot
	// take pushes, for example a Claude bridge that was never initialized
	// with the channel capability; nothing was written to it.
	LiveFallbackUnavailable LiveFallbackReason = "live_unavailable"
	// LiveFallbackNotifiedOnly means only a desktop notification was shown:
	// no open session can claim the message, so the background turn runs at
	// once.
	LiveFallbackNotifiedOnly LiveFallbackReason = "live_notified_only"
	// LiveFallbackStateUnsaved means the offer could not be recorded before
	// it was made, so it was not made: an unrecorded offer could be repeated
	// after a restart.
	LiveFallbackStateUnsaved LiveFallbackReason = "live_state_unsaved"
	// LiveFallbackUnprotected means the registered session runs without
	// tool approvals, so peer text pushed into it could act unreviewed.
	LiveFallbackUnprotected LiveFallbackReason = "live_session_unprotected"
)

// Valid reports whether the reason is a known wire value.
func (reason LiveFallbackReason) Valid() bool {
	switch reason {
	case LiveFallbackNone, LiveFallbackNotRegistered, LiveFallbackRegistrationInvalid, LiveFallbackPeerNotAllowed,
		LiveFallbackConversationNotDirect, LiveFallbackRateLimited, LiveFallbackDeclined, LiveFallbackFailed,
		LiveFallbackUnclaimed, LiveFallbackSenderUnverified, LiveFallbackPreviouslyParked, LiveFallbackUnavailable,
		LiveFallbackNotifiedOnly, LiveFallbackStateUnsaved, LiveFallbackUnprotected:
		return true
	}
	return false
}
