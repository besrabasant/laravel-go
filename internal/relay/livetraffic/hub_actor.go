// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livetraffic

import (
	"github.com/tochemey/goakt/v3/actor"
	"github.com/tochemey/goakt/v3/goaktpb"
	"google.golang.org/protobuf/proto"

	"app/internal/relay/livetraffic/trafficpb"
)

// hubActor fans every traffic event out to the watching viewers. Its mailbox
// orders the events and owns the viewer set, so it needs no locks.
type hubActor struct {
	viewers map[string]*actor.PID
}

// newHubActor returns a hub with no viewers.
func newHubActor() *hubActor {
	return &hubActor{viewers: map[string]*actor.PID{}}
}

// PreStart has nothing to prepare.
func (*hubActor) PreStart(*actor.Context) error { return nil }

// Receive registers viewers, forgets stopped ones and fans out events.
func (h *hubActor) Receive(ctx *actor.ReceiveContext) {
	switch message := ctx.Message().(type) {
	case *goaktpb.PostStart:
	case *trafficpb.Watch:
		h.watch(ctx, ctx.Sender())
	case *goaktpb.Terminated:
		delete(h.viewers, message.GetAddress())
	case *trafficpb.Routed, *trafficpb.Acknowledged:
		h.fanOut(ctx, message)
	default:
		ctx.Unhandled()
	}
}

// PostStop has nothing to release; the viewers stop with the system.
func (*hubActor) PostStop(*actor.Context) error { return nil }

// watch adds a viewer and asks to hear when it stops.
func (h *hubActor) watch(ctx *actor.ReceiveContext, viewer *actor.PID) {
	h.viewers[viewer.ID()] = viewer
	ctx.Watch(viewer)
}

// fanOut sends one event to every viewer.
func (h *hubActor) fanOut(ctx *actor.ReceiveContext, message proto.Message) {
	for _, viewer := range h.viewers {
		ctx.Tell(viewer, message)
	}
}
