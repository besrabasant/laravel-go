// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import "time"

// MaxForkedTurnsPerPeerPerHour bounds how often one allowed peer can make
// the agent answer from its working session. Each forked turn, including a
// retry, counts once; above the limit the peer gets fresh turns.
const MaxForkedTurnsPerPeerPerHour = 10

// MaxLiveOffersPerPeerPerHour bounds how often one allowed peer can push a
// message into the user's open interactive session. Above the limit the
// peer's messages go straight to background turns (journal reason
// [LiveFallbackRateLimited]).
const MaxLiveOffersPerPeerPerHour = 10

// peerRateWindow is the sliding window every per-peer budget applies to.
const peerRateWindow = time.Hour

// peerRateLimiter is a per-peer sliding-window counter, used for forked
// turns and for live-session offers. It lives in memory with the core, so a
// bridge restart resets it; the window is short enough that a restart
// grants at most one extra window.
type peerRateLimiter struct {
	limit  int                    // Events allowed per peer per window.
	events map[PeerID][]time.Time // Times of recent events, oldest first.
}

// newPeerRateLimiter returns a limiter allowing limit events per peer per hour.
func newPeerRateLimiter(limit int) *peerRateLimiter {
	return &peerRateLimiter{limit: limit, events: map[PeerID][]time.Time{}}
}

// take records an event for the peer at now and reports true, or reports
// false without recording when the peer already used its hourly budget.
func (limiter *peerRateLimiter) take(peer PeerID, now time.Time) bool {
	recent := limiter.recent(peer, now)
	if len(recent) >= limiter.limit {
		limiter.events[peer] = recent
		return false
	}
	limiter.events[peer] = append(recent, now)
	return true
}

// recent returns the peer's events still inside the window ending at now.
func (limiter *peerRateLimiter) recent(peer PeerID, now time.Time) []time.Time {
	kept := limiter.events[peer][:0]
	for _, started := range limiter.events[peer] {
		if now.Sub(started) < peerRateWindow {
			kept = append(kept, started)
		}
	}
	return kept
}
