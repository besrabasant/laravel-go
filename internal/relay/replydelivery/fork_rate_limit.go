// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import "time"

// MaxForkedTurnsPerPeerPerHour bounds how often one allowed peer can make
// the agent answer from its working session. Each forked turn, including a
// retry, counts once; above the limit the peer gets fresh turns.
const MaxForkedTurnsPerPeerPerHour = 10

// forkRateWindow is the sliding window [MaxForkedTurnsPerPeerPerHour] applies to.
const forkRateWindow = time.Hour

// forkRateLimiter is a per-peer sliding-window counter of forked turns. It
// lives in memory with the core, so a bridge restart resets it; the window is
// short enough that a restart grants at most one extra window.
type forkRateLimiter struct {
	forks map[PeerID][]time.Time // Start times of recent forks, oldest first.
}

// newForkRateLimiter returns a limiter with no recorded forks.
func newForkRateLimiter() *forkRateLimiter {
	return &forkRateLimiter{forks: map[PeerID][]time.Time{}}
}

// take records a fork for the peer at now and reports true, or reports
// false without recording when the peer already used its hourly budget.
func (limiter *forkRateLimiter) take(peer PeerID, now time.Time) bool {
	recent := limiter.recent(peer, now)
	if len(recent) >= MaxForkedTurnsPerPeerPerHour {
		limiter.forks[peer] = recent
		return false
	}
	limiter.forks[peer] = append(recent, now)
	return true
}

// recent returns the peer's forks still inside the window ending at now.
func (limiter *forkRateLimiter) recent(peer PeerID, now time.Time) []time.Time {
	kept := limiter.forks[peer][:0]
	for _, started := range limiter.forks[peer] {
		if now.Sub(started) < forkRateWindow {
			kept = append(kept, started)
		}
	}
	return kept
}
