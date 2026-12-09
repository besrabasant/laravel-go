// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livecounts

import (
	"context"
	"sync"
	"time"

	"app/internal/relay"
)

// fakeStore is a read model whose answer the test sets; it counts reads.
type fakeStore struct {
	mu      sync.Mutex
	pending relay.PendingCounts
	reads   int
}

// set replaces the counts the next read returns.
func (s *fakeStore) set(deliveries, requests int64, next *time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending = relay.PendingCounts{Deliveries: deliveries, Requests: requests, NextExpiry: next}
}

// PendingCounts returns the configured counts.
func (s *fakeStore) PendingCounts(context.Context, time.Time) (relay.PendingCounts, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reads++
	return s.pending, nil
}

// readCount reports how many reads happened.
func (s *fakeStore) readCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reads
}

// fakeClock is a manual clock: timers run only when the test advances it.
type fakeClock struct {
	mu     sync.Mutex
	now    time.Time
	timers []*fakeTimer
}

// fakeTimer is one scheduled call on a fakeClock.
type fakeTimer struct {
	at      time.Time
	f       func()
	stopped bool
}

// Stop cancels the call if it has not run.
func (t *fakeTimer) Stop() bool {
	wasPending := !t.stopped
	t.stopped = true
	return wasPending
}

// Now returns the manual time.
func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// AfterFunc records a call due d after the manual time.
func (c *fakeClock) AfterFunc(d time.Duration, f func()) Timer {
	c.mu.Lock()
	defer c.mu.Unlock()
	timer := &fakeTimer{at: c.now.Add(d), f: f}
	c.timers = append(c.timers, timer)
	return timer
}

// advance moves time by d and runs, in order, the calls now due.
func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	due := c.takeDue()
	c.mu.Unlock()
	for _, timer := range due {
		timer.f()
	}
}

// takeDue removes and returns the live calls due by now; the caller holds mu.
func (c *fakeClock) takeDue() []*fakeTimer {
	var due, later []*fakeTimer
	for _, timer := range c.timers {
		switch {
		case timer.stopped:
		case !timer.at.After(c.now):
			timer.stopped = true
			due = append(due, timer)
		default:
			later = append(later, timer)
		}
	}
	c.timers = later
	return due
}
