// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"sync/atomic"
	"time"
)

// relayActivityClock records when this bridge process last completed a
// relay call. Every call carries the bridge's session header, and the
// relay marks the session seen on each, so a recent call already does
// what a heartbeat would.
type relayActivityClock struct {
	lastCall atomic.Int64 // Unix nanoseconds of the last successful call.
}

// relayActivity is this process's relay call clock; [bearerTransport]
// records into it.
var relayActivity = &relayActivityClock{}

// record notes a successful call at now.
func (clock *relayActivityClock) record(now time.Time) {
	clock.lastCall.Store(now.UnixNano())
}

// sinceLastCall is how long ago the last call completed, or forever when
// none has.
func (clock *relayActivityClock) sinceLastCall(now time.Time) time.Duration {
	last := clock.lastCall.Load()
	if last == 0 {
		return time.Duration(1<<63 - 1)
	}
	return now.Sub(time.Unix(0, last))
}

// heartbeatWait is how long the heartbeat sleeps before it checks again:
// the rest of interval since the last call (at least a second), or a whole
// interval when no call succeeded within it, so a relay that is down is
// not asked more often than before.
func (clock *relayActivityClock) heartbeatWait(now time.Time, interval time.Duration) time.Duration {
	since := clock.sinceLastCall(now)
	if since >= interval {
		return interval
	}
	return max(interval-since, time.Second)
}

// heartbeatDue reports whether no call completed within interval.
func (clock *relayActivityClock) heartbeatDue(now time.Time, interval time.Duration) bool {
	return clock.sinceLastCall(now) >= interval
}
