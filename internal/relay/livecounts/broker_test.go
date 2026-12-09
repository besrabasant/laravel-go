// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livecounts

import (
	"context"
	"testing"
	"time"

	"app/internal/relay"
)

// brokerFixture is a broker on a fake read model and a manual clock.
type brokerFixture struct {
	store  *fakeStore
	clock  *fakeClock
	broker *Broker
}

// newBrokerFixture starts with one pending delivery and no requests.
func newBrokerFixture() brokerFixture {
	f := brokerFixture{store: &fakeStore{}, clock: &fakeClock{now: time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)}}
	f.store.set(1, 0, nil)
	f.broker = NewLiveCountsBroker(context.Background(), f.store, f.clock)
	return f
}

// subscribe opens a subscription and closes it when the test ends.
func (f brokerFixture) subscribe(t *testing.T) *Subscription {
	t.Helper()
	subscription, err := f.broker.Subscribe(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(subscription.Close)
	return subscription
}

// expect requires the next update to be want.
func expect(t *testing.T, subscription *Subscription, want Counts) {
	t.Helper()
	select {
	case got := <-subscription.Updates():
		if got != want {
			t.Fatalf("update = %+v, want %+v", got, want)
		}
	default:
		t.Fatalf("no update, want %+v", want)
	}
}

// expectNone requires no pending update.
func expectNone(t *testing.T, subscription *Subscription) {
	t.Helper()
	select {
	case got, open := <-subscription.Updates():
		if open {
			t.Fatalf("unexpected update %+v", got)
		}
	default:
	}
}

// TestSubscribeDeliversTheCurrentSnapshot gives a new subscriber the counts at once.
func TestSubscribeDeliversTheCurrentSnapshot(t *testing.T) {
	f := newBrokerFixture()
	expect(t, f.subscribe(t), Counts{PendingDeliveries: 1})
}

// TestBurstOfChangesIsRecomputedOnce reads once for five notices, after the window.
func TestBurstOfChangesIsRecomputedOnce(t *testing.T) {
	f := newBrokerFixture()
	subscription := f.subscribe(t)
	expect(t, subscription, Counts{PendingDeliveries: 1})
	f.store.set(3, 1, nil)
	for range 5 {
		f.broker.ActivityChanged(context.Background(), relay.ActivityMessageSent)
	}
	f.clock.advance(CoalesceWindow / 2)
	expectNone(t, subscription)
	f.clock.advance(CoalesceWindow)
	expect(t, subscription, Counts{PendingDeliveries: 3, PendingRequests: 1})
	if reads := f.store.readCount(); reads != 2 {
		t.Fatalf("reads = %d, want 2 (snapshot and one burst)", reads)
	}
}

// TestUnchangedCountsAreNotSentAgain skips a recompute that changed nothing.
func TestUnchangedCountsAreNotSentAgain(t *testing.T) {
	f := newBrokerFixture()
	subscription := f.subscribe(t)
	expect(t, subscription, Counts{PendingDeliveries: 1})
	f.broker.ActivityChanged(context.Background(), relay.ActivityMessageAcknowledged)
	f.clock.advance(CoalesceWindow)
	expectNone(t, subscription)
}

// TestRequestExpiryUpdatesTheCountWithoutAChange recomputes just after the next expiry.
func TestRequestExpiryUpdatesTheCountWithoutAChange(t *testing.T) {
	f := newBrokerFixture()
	expires := f.clock.Now().Add(time.Minute)
	f.store.set(0, 1, &expires)
	subscription := f.subscribe(t)
	expect(t, subscription, Counts{PendingRequests: 1})
	f.store.set(0, 0, nil)
	f.clock.advance(time.Minute)
	expectNone(t, subscription)
	f.clock.advance(expiryGrace)
	expect(t, subscription, Counts{})
}

// TestClosedSubscriptionGetsNoMoreUpdates closes the channel and keeps serving others.
func TestClosedSubscriptionGetsNoMoreUpdates(t *testing.T) {
	f := newBrokerFixture()
	subscription := f.subscribe(t)
	other := f.subscribe(t)
	expect(t, subscription, Counts{PendingDeliveries: 1})
	subscription.Close()
	f.store.set(2, 0, nil)
	f.broker.ActivityChanged(context.Background(), relay.ActivityMessageSent)
	f.clock.advance(CoalesceWindow)
	if _, open := <-subscription.Updates(); open {
		t.Fatal("closed subscription still delivers")
	}
	expect(t, other, Counts{PendingDeliveries: 2})
}

// TestSlowSubscriberGetsTheLatestCounts keeps only the newest unread value.
func TestSlowSubscriberGetsTheLatestCounts(t *testing.T) {
	f := newBrokerFixture()
	subscription := f.subscribe(t)
	for deliveries := range int64(3) {
		f.store.set(deliveries+5, 0, nil)
		f.broker.ActivityChanged(context.Background(), relay.ActivityMessageSent)
		f.clock.advance(CoalesceWindow)
	}
	expect(t, subscription, Counts{PendingDeliveries: 7})
}

// TestChangesWithoutSubscribersReadNothing avoids database reads nobody would see.
func TestChangesWithoutSubscribersReadNothing(t *testing.T) {
	f := newBrokerFixture()
	f.broker.ActivityChanged(context.Background(), relay.ActivityRequestOpened)
	f.clock.advance(CoalesceWindow)
	if reads := f.store.readCount(); reads != 0 {
		t.Fatalf("reads = %d, want 0", reads)
	}
}
