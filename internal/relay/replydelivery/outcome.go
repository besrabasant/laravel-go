// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

// Outcome classifies how one reply attempt ended and selects the next
// attempt. The values are persisted in the turn journal, so they are stable
// wire strings; never reuse or rename one.
type Outcome string

const (
	// OutcomeAcknowledged means the message left the inbox during the turn:
	// the provider acknowledged it through its own relay tools.
	OutcomeAcknowledged Outcome = "acknowledged"
	// OutcomeNotAcknowledged means the provider ran to completion but left
	// the message pending, either deliberately (unsafe request) or because
	// it gave up.
	OutcomeNotAcknowledged Outcome = "not_acknowledged"
	// OutcomeBridgeUnavailable means the relay could not be reached: the
	// child bridge did not start before the turn, so no model turn ran, or
	// the inbox could not be read to verify acknowledgement afterwards.
	OutcomeBridgeUnavailable Outcome = "bridge_unavailable"
	// OutcomeProviderFailed means the provider CLI could not start, exited
	// with an error, or its turn could not be set up.
	OutcomeProviderFailed Outcome = "provider_failed"
	// OutcomeTimedOut means the turn hit its own time limit and was stopped.
	OutcomeTimedOut Outcome = "timed_out"
	// OutcomeSessionBusy means the provider thread for the message's relay
	// conversation was open in another process, so neither the relay check
	// nor a model turn ran.
	OutcomeSessionBusy Outcome = "session_busy"
	// OutcomeLiveOffered means the message was pushed into the user's open
	// session and no background turn ran; it is journaled only and never
	// sets a retry. The claim timeout decides whether a turn follows.
	OutcomeLiveOffered Outcome = "live_offered"
	// OutcomeLiveOfferedUnprotected is [OutcomeLiveOffered] for a session
	// that runs without user approvals and took the push only because the
	// user allow-listed the sender for such sessions. The push carried a
	// fixed untrusted-peer notice; it is never user approval.
	OutcomeLiveOfferedUnprotected Outcome = "live_offered_unprotected"
)

// Valid reports whether the outcome is one of the known wire values, so
// adapters can reject unknown values read back from disk.
func (outcome Outcome) Valid() bool {
	switch outcome {
	case OutcomeAcknowledged, OutcomeNotAcknowledged, OutcomeBridgeUnavailable, OutcomeProviderFailed, OutcomeTimedOut,
		OutcomeSessionBusy, OutcomeLiveOffered, OutcomeLiveOfferedUnprotected:
		return true
	}
	return false
}

// FailureClass names why an attempt did not go cleanly, in more detail than
// its [Outcome]. It is diagnostic only and never affects the schedule. It is
// a stable wire value in the turn journal and never carries message text,
// prompts, or provider output.
type FailureClass string

const (
	// FailureNone marks an attempt with nothing to report.
	FailureNone FailureClass = ""
	// FailureBridgeStart means the reachability check failed before the turn.
	FailureBridgeStart FailureClass = "bridge_start_failed"
	// FailureInboxUnreadable means acknowledgement could not be verified.
	FailureInboxUnreadable FailureClass = "inbox_unreadable"
	// FailureProviderNotFound means the provider CLI is not installed.
	FailureProviderNotFound FailureClass = "provider_not_found"
	// FailureProviderExit means the provider CLI exited with a non-zero status.
	FailureProviderExit FailureClass = "provider_exit_status"
	// FailureProviderError covers any other launch error, such as a
	// workspace or session-file failure.
	FailureProviderError FailureClass = "provider_error"
	// FailureTimeLimit means the turn was stopped by its own time limit.
	FailureTimeLimit FailureClass = "time_limit"
	// FailureSessionNotRecorded means the provider exited cleanly without
	// reporting a resumable session; the next turn starts a fresh one.
	FailureSessionNotRecorded FailureClass = "session_not_recorded"
	// FailureSessionOpenElsewhere means another process, such as the user's
	// interactive provider CLI, had the relay conversation's provider thread
	// open when the turn was due.
	FailureSessionOpenElsewhere FailureClass = "provider_session_open"
)

// Valid reports whether the class is one of the known wire values.
func (class FailureClass) Valid() bool {
	switch class {
	case FailureNone, FailureBridgeStart, FailureInboxUnreadable, FailureProviderNotFound,
		FailureProviderExit, FailureProviderError, FailureTimeLimit, FailureSessionNotRecorded,
		FailureSessionOpenElsewhere:
		return true
	}
	return false
}
