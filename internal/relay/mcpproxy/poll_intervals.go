// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"time"
)

// Default inbox poll intervals. While the relay's Socket.IO wake events
// arrive, a poll only catches a lost wake, so it runs once a minute; while
// they do not, polling is the only way to see new messages.
const (
	DefaultInboxPollConnected    = 60 * time.Second
	DefaultInboxPollDisconnected = 5 * time.Second
)

// pollIntervals is the longest wait between inbox polls in each wake
// state. Zero fields select the defaults.
//
// Example: pollIntervals{Connected: 2 * time.Minute} polls every two
// minutes while connected and every five seconds otherwise.
type pollIntervals struct {
	Connected    time.Duration
	Disconnected time.Duration
}

// forState returns the wait for the current wake connection state.
func (intervals pollIntervals) forState(connected bool) time.Duration {
	if connected {
		return orDefault(intervals.Connected, DefaultInboxPollConnected)
	}
	return orDefault(intervals.Disconnected, DefaultInboxPollDisconnected)
}

// orDefault returns value, or fallback when value is not positive.
func orDefault(value, fallback time.Duration) time.Duration {
	if value <= 0 {
		return fallback
	}
	return value
}

// waitForPoll returns after a wake, the interval for wake's current state,
// or false once ctx ends. A disconnect also wakes, so a poller that was
// waiting the connected interval polls at once and then polls fast.
func waitForPoll(ctx context.Context, wake *relayWake, wakeups <-chan struct{}, intervals pollIntervals) bool {
	timer := time.NewTimer(intervals.forState(wake.Connected()))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-wakeups:
	case <-timer.C:
	}
	return true
}
