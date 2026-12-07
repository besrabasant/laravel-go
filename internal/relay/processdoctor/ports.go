// SPDX-License-Identifier: MIT
// Version: 1.0.0

package processdoctor

import (
	"errors"
	"time"
)

// ErrProcessGone is returned by [Signaller] when the process exited or its
// PID now belongs to another process.
var ErrProcessGone = errors.New("process is gone")

// ProcessTable lists the current user's provider CLI processes and relay
// bridges, excluding the calling process and its ancestors. Adapter: /proc.
type ProcessTable interface {
	ProviderProcesses() ([]ProcessSnapshot, error)
}

// ProcessIdentity reports whether the process with pid that started at
// startedAt is still running; a zombie or a reused PID is not.
type ProcessIdentity interface {
	Running(pid ProcessID, startedAt time.Time) (bool, error)
}

// Signaller sends a stop signal only to the exact process identified by pid
// and startedAt, returning [ErrProcessGone] otherwise.
type Signaller interface {
	Signal(pid ProcessID, startedAt time.Time, signal StopSignal) error
}

// LockTable lists Antigravity presence locks that are held and every Agent
// Relay watcher lock, held or not. Adapter: /proc/locks.
type LockTable interface {
	Locks() ([]HeldLock, error)
}

// Clock supplies time and waiting so sampling and grace periods can be
// tested without sleeping.
type Clock interface {
	Now() time.Time
	Sleep(duration time.Duration)
}

// DoctorPorts groups the adapters the doctor needs. Every field is
// required.
type DoctorPorts struct {
	Processes ProcessTable
	Identity  ProcessIdentity
	Signals   Signaller
	Locks     LockTable
	Clock     Clock
}
