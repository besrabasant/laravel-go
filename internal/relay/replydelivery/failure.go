// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import "errors"

// ErrTurnTimedOut is wrapped by [ReplyTurnLauncher] adapters when a turn is
// stopped by its own time limit rather than by the caller's cancellation.
var ErrTurnTimedOut = errors.New("reply turn timed out")

// ErrSessionNotRecorded is wrapped by [ReplyTurnLauncher] adapters when the
// provider exited cleanly but reported no resumable session. It is not a
// delivery failure: the turn ran, so the outcome is judged by acknowledgement
// alone, and [FailureSessionNotRecorded] is journaled for diagnosis.
var ErrSessionNotRecorded = errors.New("provider turn did not report a resumable session")

// TurnFailure lets a launcher adapter name a [FailureClass] the core cannot
// infer from the error alone, such as a missing provider CLI. The wrapped
// error stays available to errors.Is and errors.As.
//
// Example:
//
//	return replydelivery.NewTurnFailure(replydelivery.FailureProviderNotFound, err)
type TurnFailure struct {
	// Class is the journaled failure class.
	Class FailureClass
	// Err is the underlying launch error; never message text or output.
	Err error
}

// NewTurnFailure tags a launch error with its failure class.
func NewTurnFailure(class FailureClass, err error) error {
	return TurnFailure{Class: class, Err: err}
}

// Error returns the underlying error's text.
func (failure TurnFailure) Error() string { return failure.Err.Error() }

// Unwrap exposes the underlying error.
func (failure TurnFailure) Unwrap() error { return failure.Err }

// exitCoder matches process errors that carry an exit status (for example
// *exec.ExitError) without importing process packages into the core.
type exitCoder interface{ ExitCode() int }

// launchResult is what a launcher's returned error says about the turn,
// before acknowledgement is known.
type launchResult struct {
	failure  Outcome      // Failure outcome, empty when the provider exited cleanly.
	class    FailureClass // Diagnostic class for the journal.
	exitCode *int         // Provider exit status, when it exited with one.
}

// classifyLaunch maps a [ReplyTurnLauncher] error to a launch result.
func classifyLaunch(err error) launchResult {
	switch {
	case err == nil:
		return launchResult{}
	case errors.Is(err, ErrSessionNotRecorded):
		return launchResult{class: FailureSessionNotRecorded}
	case errors.Is(err, ErrTurnTimedOut):
		return launchResult{failure: OutcomeTimedOut, class: FailureTimeLimit}
	}
	return classifyProviderFailure(err)
}

// classifyProviderFailure prefers the exit status, then an adapter-supplied
// class, then the generic provider error class.
func classifyProviderFailure(err error) launchResult {
	result := launchResult{failure: OutcomeProviderFailed, class: FailureProviderError}
	var tagged TurnFailure
	if errors.As(err, &tagged) {
		result.class = tagged.Class
	}
	var coded exitCoder
	if errors.As(err, &coded) {
		code := coded.ExitCode()
		result.class, result.exitCode = FailureProviderExit, &code
	}
	return result
}

// settle combines the launch result with the acknowledgement check. An
// acknowledged message is handled whatever the process reported; otherwise a
// launch failure wins, then an unreadable inbox, and a clean run that left
// the message pending is a deliberate non-acknowledgement.
func (result launchResult) settle(acknowledged bool, verifyErr error) (Outcome, FailureClass) {
	switch {
	case verifyErr == nil && acknowledged:
		return OutcomeAcknowledged, result.class
	case result.failure != "":
		return result.failure, result.class
	case verifyErr != nil:
		return OutcomeBridgeUnavailable, FailureInboxUnreadable
	}
	return OutcomeNotAcknowledged, result.class
}
