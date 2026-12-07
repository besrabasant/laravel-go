// SPDX-License-Identifier: MIT
// Version: 1.0.0

package processdoctor

import (
	"errors"
	"time"
)

// stopGrace is how long the doctor waits after each signal before
// escalating to the next.
const stopGrace = 3 * time.Second

// stopPollInterval is how often the doctor checks whether a signalled
// process has exited.
const stopPollInterval = 100 * time.Millisecond

// StopSignal is one step of the stop escalation.
type StopSignal int

const (
	// StopTerminate asks the process to exit (SIGTERM).
	StopTerminate StopSignal = iota
	// StopHangup tells the process its terminal is gone (SIGHUP).
	StopHangup
	// StopKill ends the process unconditionally (SIGKILL).
	StopKill
)

// String returns the signal name.
func (signal StopSignal) String() string {
	return [...]string{"SIGTERM", "SIGHUP", "SIGKILL"}[signal]
}

// stopEscalation is the order of signals. Agent CLIs have been seen
// ignoring SIGTERM and SIGHUP, so SIGKILL ends the sequence.
var stopEscalation = []StopSignal{StopTerminate, StopHangup, StopKill}

// StopResult is how a stop attempt ended.
type StopResult string

const (
	// StopExited means the process exited after a signal.
	StopExited StopResult = "exited"
	// StopAlreadyGone means it exited before any signal was sent.
	StopAlreadyGone StopResult = "already gone"
	// StopStillRunning means it survived SIGKILL's grace period, for
	// example in uninterruptible I/O.
	StopStillRunning StopResult = "still running"
	// StopFailed means a signal or check failed; see StopAction.Err.
	StopFailed StopResult = "failed"
)

// StopAction records what the doctor did to one process.
type StopAction struct {
	Process ProcessSnapshot
	Sent    []StopSignal
	Result  StopResult
	Err     error
}

// StopOrphans stops every [Suspect.Stoppable] process in the report with
// SIGTERM, then SIGHUP, then SIGKILL, waiting [stopGrace] after each, and
// returns what it did. Every signal targets the exact process identity from
// the report, so a PID reused since the diagnosis is left alone.
func (doctor ProcessDoctor) StopOrphans(report Report) []StopAction {
	var actions []StopAction
	for _, suspect := range report.Suspects {
		if suspect.Stoppable() {
			actions = append(actions, doctor.stop(suspect.Process))
		}
	}
	return actions
}

// stop runs the escalation for one process until it exits.
func (doctor ProcessDoctor) stop(process ProcessSnapshot) StopAction {
	action := StopAction{Process: process, Result: StopStillRunning}
	for _, signal := range stopEscalation {
		if doctor.escalate(&action, signal) {
			break
		}
	}
	return action
}

// escalate sends one signal and waits for exit. It reports true when the
// attempt has ended, successfully or not.
func (doctor ProcessDoctor) escalate(action *StopAction, signal StopSignal) bool {
	err := doctor.ports.Signals.Signal(action.Process.PID, action.Process.StartedAt, signal)
	if errors.Is(err, ErrProcessGone) {
		action.Result = goneResult(action.Sent)
		return true
	}
	if err != nil {
		action.Result, action.Err = StopFailed, err
		return true
	}
	action.Sent = append(action.Sent, signal)
	return doctor.awaitExit(action)
}

// awaitExit polls until the process exits or [stopGrace] passes.
func (doctor ProcessDoctor) awaitExit(action *StopAction) bool {
	for waited := time.Duration(0); waited < stopGrace; waited += stopPollInterval {
		doctor.ports.Clock.Sleep(stopPollInterval)
		running, err := doctor.ports.Identity.Running(action.Process.PID, action.Process.StartedAt)
		if err != nil {
			action.Result, action.Err = StopFailed, err
			return true
		}
		if !running {
			action.Result = StopExited
			return true
		}
	}
	return false
}

// goneResult distinguishes a process that exited after an earlier signal
// from one that was gone before the first.
func goneResult(sent []StopSignal) StopResult {
	if len(sent) == 0 {
		return StopAlreadyGone
	}
	return StopExited
}
