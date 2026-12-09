// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import "time"

// TurnRecord is the journal entry for one reply attempt. It holds identifiers
// and outcome metadata only; message text, prompts, and provider output are
// never part of it because they may contain decrypted content.
type TurnRecord struct {
	// StartedAt is when the attempt began, before the reachability check.
	StartedAt time.Time
	// FinishedAt is when the outcome was known.
	FinishedAt time.Time
	// MessageID and ConversationID identify the message the turn handled.
	MessageID      MessageID
	ConversationID ConversationID
	// Sender is the relay agent that sent the message; zero when unknown.
	Sender PeerID
	// Outcome is the classified result that set the next attempt.
	Outcome Outcome
	// FailureClass explains a failed or degraded attempt; empty otherwise.
	FailureClass FailureClass
	// ExitCode is the provider process exit code when it exited with one;
	// nil when no process ran or it exited cleanly.
	ExitCode *int
	// ReplyMode is how the turn ran; empty when no turn ran because the
	// relay was unreachable.
	ReplyMode ReplyMode
	// Fallback is why a fresh turn ran although working-session replies are
	// enabled; [FallbackNone] otherwise.
	Fallback FallbackReason
	// LiveFallback is why a background turn ran although live-session
	// delivery is enabled; [LiveFallbackNone] otherwise.
	LiveFallback LiveFallbackReason
	// FullFallback is why the turn ran relay-only although full background
	// turns are configured; empty for a full turn or with full mode off.
	FullFallback FullFallbackReason
	// BridgeError is the reachability failure that stopped the attempt
	// before a model turn, empty otherwise. The probe runs only MCP
	// initialize, so it cannot contain message text.
	BridgeError string
}

// Acknowledged reports whether the turn handled the message.
func (record TurnRecord) Acknowledged() bool {
	return record.Outcome == OutcomeAcknowledged
}
