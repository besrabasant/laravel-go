// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livecounts

import "time"

// Clock supplies the broker's time and timers, so tests can run a burst or
// an expiry without sleeping.
type Clock interface {
	// Now is the time the read model counts at.
	Now() time.Time
	// AfterFunc runs f once after d, on its own goroutine.
	AfterFunc(d time.Duration, f func()) Timer
}

// Timer is a scheduled call that can be cancelled.
type Timer interface {
	// Stop cancels the call; it reports false when the call already ran or
	// was stopped. A call that is already running still finishes.
	Stop() bool
}

// SystemClock is the [Clock] adapter backed by the time package.
type SystemClock struct{}

// NewSystemClock returns the wall clock.
func NewSystemClock() SystemClock {
	return SystemClock{}
}

// Now returns the current wall-clock time.
func (SystemClock) Now() time.Time {
	return time.Now()
}

// AfterFunc schedules f with [time.AfterFunc].
func (SystemClock) AfterFunc(d time.Duration, f func()) Timer {
	return time.AfterFunc(d, f)
}
