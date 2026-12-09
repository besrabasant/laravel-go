// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livecounts

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"app/internal/relay"
)

// CoalesceWindow is how long the broker waits after a change before it
// recomputes, so a burst of mutations costs one read.
const CoalesceWindow = 250 * time.Millisecond

// expiryGrace moves the expiry refresh just past expires_at: a request
// expires only once the time is after it.
const expiryGrace = time.Millisecond

// Broker is the live counts subject (observer pattern). It implements
// [relay.ActivityObserver]: each notice schedules one coalesced recompute
// from the read model, and subscribers receive the counts only when they
// changed. It is safe for concurrent use.
type Broker struct {
	store relay.PendingCountStore
	clock Clock
	// ctx is the application context used by timer-driven reads, which
	// outlive the request that caused them.
	ctx context.Context
	// refreshing serializes read-and-publish so results apply in order.
	refreshing sync.Mutex

	mu          sync.Mutex
	subscribers map[*Subscription]struct{}
	current     Counts
	known       bool
	burst       Timer
	expiry      Timer
}

// NewLiveCountsBroker builds a broker reading store at clock's time. ctx
// must carry what store needs (for the SQL store, the application's scope).
func NewLiveCountsBroker(ctx context.Context, store relay.PendingCountStore, clock Clock) *Broker {
	return &Broker{store: store, clock: clock, ctx: ctx, subscribers: make(map[*Subscription]struct{})}
}

// ActivityChanged schedules one recompute after [CoalesceWindow] unless one
// is already scheduled. Without subscribers it does nothing; the next
// subscriber reads fresh counts anyway.
func (b *Broker) ActivityChanged(context.Context, relay.ActivityChange) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.burst == nil && len(b.subscribers) > 0 {
		b.burst = b.clock.AfterFunc(CoalesceWindow, b.refreshBurst)
	}
}

// Subscribe reads the current counts and returns a subscription whose
// channel already holds them. The caller must Close it.
func (b *Broker) Subscribe(ctx context.Context) (*Subscription, error) {
	subscription := newSubscription(b)
	err := b.refresh(ctx, func() {
		b.subscribers[subscription] = struct{}{}
		subscription.offer(b.current)
	})
	if err != nil {
		return nil, err
	}
	return subscription, nil
}

// refreshBurst runs the coalesced recompute. It clears the burst first, so a
// change during the read schedules another recompute.
func (b *Broker) refreshBurst() {
	b.mu.Lock()
	b.burst = nil
	b.mu.Unlock()
	b.refreshInBackground()
}

// refreshInBackground recomputes on a timer, where a failure can only be
// logged; the next change or subscriber retries.
func (b *Broker) refreshInBackground() {
	if err := b.refresh(b.ctx, nil); err != nil {
		slog.WarnContext(b.ctx, "refresh live relay counts", "error", err)
	}
}

// refresh reads the counts, publishes a change, runs join under the lock
// (to add a subscriber at a consistent snapshot), then re-arms the expiry.
func (b *Broker) refresh(ctx context.Context, join func()) error {
	b.refreshing.Lock()
	defer b.refreshing.Unlock()
	pending, err := b.store.PendingCounts(ctx, b.clock.Now())
	if err != nil {
		return fmt.Errorf("read live relay counts: %w", err)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.publish(countsOf(pending))
	if join != nil {
		join()
	}
	b.armExpiry(pending.NextExpiry)
	return nil
}

// publish sends counts to every subscriber when they differ from the last
// published value. The caller holds mu.
func (b *Broker) publish(counts Counts) {
	if b.known && counts == b.current {
		return
	}
	b.current, b.known = counts, true
	for subscription := range b.subscribers {
		subscription.offer(counts)
	}
}

// armExpiry replaces the expiry timer with one just after next, so an
// expiring request leaves the count without polling. The caller holds mu.
func (b *Broker) armExpiry(next *time.Time) {
	stopTimer(&b.expiry)
	if next == nil || len(b.subscribers) == 0 {
		return
	}
	delay := max(next.Sub(b.clock.Now()), 0) + expiryGrace
	b.expiry = b.clock.AfterFunc(delay, b.refreshInBackground)
}

// unsubscribe removes subscription and closes its channel; the last one
// leaving stops the timers. The caller must not hold mu.
func (b *Broker) unsubscribe(subscription *Subscription) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.subscribers, subscription)
	subscription.shut()
	if len(b.subscribers) == 0 {
		stopTimer(&b.burst)
		stopTimer(&b.expiry)
	}
}

// stopTimer stops and forgets the timer at slot, if any.
func stopTimer(slot *Timer) {
	if *slot != nil {
		(*slot).Stop()
		*slot = nil
	}
}

var _ relay.ActivityObserver = (*Broker)(nil)
