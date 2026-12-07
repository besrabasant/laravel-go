// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Package processdoctor finds provider CLI processes (agy, claude, codex) and
// Agent Relay bridges that lost their terminal or their parent, and can stop
// the ones that are both detached and idle.
//
// The package is the core of the doctor hexagon and makes no OS calls:
// process listings, lock holders, signals, and time arrive through the ports
// in ports.go; the Linux /proc adapter lives in the procfs subpackage. Its
// output never contains message content, environment variables, or command
// arguments beyond the program name and an Agent Relay bridge's client and
// hashed installation ID.
package processdoctor

import "time"

// ProcessID is an operating-system process ID.
type ProcessID int

// TerminalState says whether a process still has the terminal it was
// started on.
type TerminalState int

const (
	// TerminalNone means stdin, stdout, and stderr are not terminals, as
	// for daemons and relay-started turns.
	TerminalNone TerminalState = iota
	// TerminalAttached means the process has a live terminal.
	TerminalAttached
	// TerminalGone means stdio points at a deleted pseudo-terminal, or at a
	// pseudo-terminal that is no longer the controlling terminal: the
	// window was closed but the process kept running.
	TerminalGone
)

// String returns the report label.
func (state TerminalState) String() string {
	return [...]string{"none", "attached", "gone"}[state]
}

// ParentKind says whether a process still has the parent that started it.
type ParentKind int

const (
	// ParentProcess means the parent is an ordinary process.
	ParentProcess ParentKind = iota
	// ParentInit means the process was reparented to PID 1.
	ParentInit
	// ParentUserManager means it was reparented to the user's service
	// manager (systemd --user), which adopts orphans of the login session.
	ParentUserManager
)

// String returns the report label.
func (kind ParentKind) String() string {
	return [...]string{"process", "init", "user manager"}[kind]
}

// ProcessSnapshot is what an adapter reports about one provider process at
// one moment. StartedAt also identifies the process, so a reused PID is
// never mistaken for it.
type ProcessSnapshot struct {
	PID       ProcessID
	Identity  CommandIdentity
	Parent    ParentKind
	ParentPID ProcessID
	Terminal  TerminalState
	StartedAt time.Time
	CPUTime   time.Duration // User plus system CPU time consumed so far.
}

// Detached reports whether the process lost its terminal or its parent.
func (snapshot ProcessSnapshot) Detached() bool {
	return snapshot.Terminal == TerminalGone || snapshot.Parent != ParentProcess
}
