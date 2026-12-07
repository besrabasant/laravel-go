// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import "strings"

// AppServerErrorReason is the one property of a daemon error message the
// relay acts on; the message itself is discarded.
type AppServerErrorReason int

const (
	// ReasonUnrecognised is every error the relay does not single out.
	ReasonUnrecognised AppServerErrorReason = iota
	// ReasonNoRollout means the thread has no rollout on disk yet: a new
	// Codex window before its first turn. thread/resume fails with it.
	ReasonNoRollout
)

// noRolloutPrefix starts the daemon's message for a thread without a
// rollout, as observed on Codex 0.174.0.
//
// Example: "no rollout found for thread id 019a..."
const noRolloutPrefix = "no rollout found for thread id"

// classifyAppServerError maps a daemon error message to a reason.
func classifyAppServerError(message string) AppServerErrorReason {
	if strings.HasPrefix(message, noRolloutPrefix) {
		return ReasonNoRollout
	}
	return ReasonUnrecognised
}
