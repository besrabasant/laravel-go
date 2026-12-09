// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Package livetraffic is the GoAkt adapter that pushes the relay's message
// traffic to open dashboards as it happens. It implements the relay core's
// [relay.TrafficObserver] port: a hub actor fans each committed send and
// acknowledgement out to one viewer actor per open dashboard stream. Events
// carry numbers only and nothing is kept: a dashboard that connects later
// sees only later traffic.
package livetraffic

import (
	"context"
	"fmt"
	"sync/atomic"

	"github.com/tochemey/goakt/v3/actor"
	"google.golang.org/protobuf/proto"

	"app/internal/relay"
	"app/internal/relay/livetraffic/trafficpb"
)

// viewerBuffer is how many events a slow dashboard may fall behind by before
// it loses the oldest.
const viewerBuffer = 64

// Hub is the live traffic facade: the relay's traffic observer and the
// dashboard streams' subscription point.
type Hub struct {
	system  actor.ActorSystem
	hub     *actor.PID
	viewers atomic.Uint64
}

// MessageRouted hands a committed send to the hub actor.
func (h *Hub) MessageRouted(ctx context.Context, route relay.TrafficRoute) {
	h.tell(ctx, routedMessage(route))
}

// MessageAcknowledged hands a committed acknowledgement to the hub actor.
func (h *Hub) MessageAcknowledged(ctx context.Context, ack relay.TrafficAck) {
	h.tell(ctx, acknowledgedMessage(ack))
}

// Subscribe starts a viewer actor for one dashboard stream and registers it
// with the hub before returning, so it gets every event reported after this
// call. Close the subscription when the stream ends.
func (h *Hub) Subscribe(ctx context.Context) (*Subscription, error) {
	viewer := newViewerActor(viewerBuffer)
	name := fmt.Sprintf("traffic-viewer-%d", h.viewers.Add(1))
	pid, err := h.system.Spawn(ctx, name, viewer, actor.WithLongLived())
	if err != nil {
		return nil, fmt.Errorf("start live traffic viewer: %w", err)
	}
	subscription := &Subscription{pid: pid, events: viewer.out}
	// Sent as the viewer, so the hub learns who is watching; the hub's
	// mailbox puts it ahead of any later event.
	if err := pid.Tell(ctx, h.hub, &trafficpb.Watch{}); err != nil {
		subscription.Close()
		return nil, fmt.Errorf("register live traffic viewer: %w", err)
	}
	return subscription, nil
}

// tell enqueues message for the hub. It is a best-effort hint: a request
// that already ended still reports its committed change, and a stopped
// system drops it.
func (h *Hub) tell(ctx context.Context, message proto.Message) {
	_ = actor.Tell(context.WithoutCancel(ctx), h.hub, message)
}
