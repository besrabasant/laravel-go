// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Package procfs implements the process doctor's ports on Linux by reading
// /proc and /proc/locks, and by signalling through pidfds. On other systems
// [NewSystemDoctorPorts] returns [ErrUnsupported].
//
// It reads only process metadata (stat, ownership, command line, and the
// targets of file descriptors 0-2); it never reads environment variables or
// process memory, and passes command lines only to
// processdoctor.IdentifyCommand, which keeps the program name and a relay
// bridge's client and hashed installation ID.
package procfs

import (
	"errors"
	"time"
)

// ErrUnsupported means the doctor cannot inspect processes on this system.
var ErrUnsupported = errors.New("process doctor is not supported on this operating system")

// SystemClock is the production processdoctor.Clock.
type SystemClock struct{}

// Now returns the wall-clock time.
func (SystemClock) Now() time.Time { return time.Now() }

// Sleep pauses the calling goroutine.
func (SystemClock) Sleep(duration time.Duration) { time.Sleep(duration) }
