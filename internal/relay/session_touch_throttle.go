// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relay

import (
	"sync"
	"time"
)

// sessionTouchInterval is the longest a session's stored last-seen time may
// lag behind its latest call. It matches the store's own write throttle, so
// readers see the same staleness as before the in-memory check existed.
const sessionTouchInterval = 30 * time.Second

// sessionTouchPruneSize is the map size at which stale entries are dropped,
// so a long-running server does not keep one entry per session forever.
const sessionTouchPruneSize = 4096

// sessionTouchThrottle remembers, in this server process only, when each
// session's last-seen time was last written. It lets the relay skip the
// store call for every authenticated request within the interval. Several
// server processes each keep their own copy, so the store still sees at
// most one write per session per interval per process.
type sessionTouchThrottle struct {
	interval time.Duration
	mu       sync.Mutex
	touched  map[int64]time.Time
}

// newSessionTouchThrottle returns a throttle that allows one touch per
// session per interval.
func newSessionTouchThrottle(interval time.Duration) *sessionTouchThrottle {
	return &sessionTouchThrottle{interval: interval, touched: map[int64]time.Time{}}
}

// claim reports whether the session's last-seen time is due to be written
// at now, and if so records now as its latest touch. A caller whose write
// then fails calls release so the next request tries again.
func (throttle *sessionTouchThrottle) claim(sessionID int64, now time.Time) bool {
	throttle.mu.Lock()
	defer throttle.mu.Unlock()
	if last, seen := throttle.touched[sessionID]; seen && now.Sub(last) < throttle.interval {
		return false
	}
	if len(throttle.touched) >= sessionTouchPruneSize {
		throttle.pruneBefore(now.Add(-throttle.interval))
	}
	throttle.touched[sessionID] = now
	return true
}

// release forgets a claimed touch whose write did not happen.
func (throttle *sessionTouchThrottle) release(sessionID int64) {
	throttle.mu.Lock()
	defer throttle.mu.Unlock()
	delete(throttle.touched, sessionID)
}

// pruneBefore drops touches older than cutoff; the caller holds the lock.
func (throttle *sessionTouchThrottle) pruneBefore(cutoff time.Time) {
	for sessionID, last := range throttle.touched {
		if last.Before(cutoff) {
			delete(throttle.touched, sessionID)
		}
	}
}
