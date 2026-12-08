// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

// FullFallbackReason records why a turn ran relay-only although full
// background turns are configured. It is a stable wire value in the turn
// journal and in session notes; never reuse or rename one.
type FullFallbackReason string

const (
	// FullFallbackNone marks a full turn, or full mode being off.
	FullFallbackNone FullFallbackReason = ""
	// FullFallbackPolicyInvalid means the settings file is unreadable or invalid.
	FullFallbackPolicyInvalid FullFallbackReason = "full_policy_invalid"
	// FullFallbackDirectoryMissing means the configured directory is gone or moved.
	FullFallbackDirectoryMissing FullFallbackReason = "full_directory_missing"
	// FullFallbackUnsupported means this provider has no full-turn launcher.
	FullFallbackUnsupported FullFallbackReason = "full_unsupported"
	// FullFallbackPeerNotAllowed means the sender is not a full-turn peer.
	FullFallbackPeerNotAllowed FullFallbackReason = "full_peer_not_allowed"
	// FullFallbackSenderUnverified means the MLS signature did not prove the sender.
	FullFallbackSenderUnverified FullFallbackReason = "full_sender_unverified"
	// FullFallbackConversationNotDirect means the conversation is not direct
	// with the sender, or that could not be confirmed.
	FullFallbackConversationNotDirect FullFallbackReason = "full_conversation_not_direct"
	// FullFallbackRateLimited means the sender used its hourly full-turn budget.
	FullFallbackRateLimited FullFallbackReason = "full_rate_limited"
	// FullFallbackNotStarted means the full turn exited before it started.
	FullFallbackNotStarted FullFallbackReason = "full_not_started"
)

// Valid reports whether the reason is a known wire value.
func (reason FullFallbackReason) Valid() bool {
	switch reason {
	case FullFallbackNone, FullFallbackPolicyInvalid, FullFallbackDirectoryMissing, FullFallbackUnsupported,
		FullFallbackPeerNotAllowed, FullFallbackSenderUnverified, FullFallbackConversationNotDirect,
		FullFallbackRateLimited, FullFallbackNotStarted:
		return true
	}
	return false
}
