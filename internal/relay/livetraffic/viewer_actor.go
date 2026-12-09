// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livetraffic

import (
	"github.com/tochemey/goakt/v3/actor"
	"github.com/tochemey/goakt/v3/goaktpb"
)

// viewerActor is one open dashboard stream. It hands events to the stream
// through a bounded buffer: a stream that falls behind loses its oldest
// events and never slows the hub.
type viewerActor struct {
	out chan Event
}

// newViewerActor returns a viewer buffering up to size events.
func newViewerActor(size int) *viewerActor {
	return &viewerActor{out: make(chan Event, size)}
}

// PreStart has nothing to prepare.
func (*viewerActor) PreStart(*actor.Context) error { return nil }

// Receive buffers each traffic event.
func (v *viewerActor) Receive(ctx *actor.ReceiveContext) {
	if _, started := ctx.Message().(*goaktpb.PostStart); started {
		return
	}
	if event, ok := eventOf(ctx.Message()); ok {
		v.offer(event)
		return
	}
	ctx.Unhandled()
}

// PostStop ends the stream; it runs after the last Receive, so no event is
// sent on the closed channel.
func (v *viewerActor) PostStop(*actor.Context) error {
	close(v.out)
	return nil
}

// offer buffers event, dropping the oldest buffered event when full. The
// actor is the only sender, so after one drop there is room.
func (v *viewerActor) offer(event Event) {
	select {
	case v.out <- event:
		return
	default:
	}
	select {
	case <-v.out:
	default:
	}
	v.out <- event
}
