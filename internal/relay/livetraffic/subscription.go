// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livetraffic

import (
	"context"

	"github.com/tochemey/goakt/v3/actor"
)

// Subscription is one dashboard stream's view of live traffic.
type Subscription struct {
	pid    *actor.PID
	events <-chan Event
}

// Events delivers traffic in order; it closes when the subscription or the
// actor system stops.
func (s *Subscription) Events() <-chan Event {
	return s.events
}

// Close stops the viewer actor; the hub forgets it when told it stopped.
func (s *Subscription) Close() {
	_ = s.pid.Shutdown(context.Background())
}
