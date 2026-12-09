// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livecounts

// Subscription receives the latest [Counts] from a [Broker]. Its channel
// holds one value: a slow reader skips intermediate values and always gets
// the newest, so the broker never blocks on a subscriber.
type Subscription struct {
	broker  *Broker
	updates chan Counts
	closed  bool
}

// newSubscription returns an open subscription to broker.
func newSubscription(broker *Broker) *Subscription {
	return &Subscription{broker: broker, updates: make(chan Counts, 1)}
}

// Updates delivers the snapshot taken at subscription, then every change.
// It is closed by [Subscription.Close].
func (s *Subscription) Updates() <-chan Counts {
	return s.updates
}

// Close unsubscribes and closes the updates channel. It is safe to call more
// than once and from any goroutine.
func (s *Subscription) Close() {
	s.broker.unsubscribe(s)
}

// offer replaces any unread value with counts. The broker calls it while
// holding its lock, so it is the only sender and the final send cannot block.
func (s *Subscription) offer(counts Counts) {
	select {
	case s.updates <- counts:
		return
	default:
	}
	select {
	case <-s.updates:
	default:
	}
	select {
	case s.updates <- counts:
	default:
	}
}

// shut closes the channel once; the broker calls it under its lock.
func (s *Subscription) shut() {
	if !s.closed {
		s.closed = true
		close(s.updates)
	}
}
