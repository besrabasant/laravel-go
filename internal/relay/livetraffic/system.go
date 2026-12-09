// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livetraffic

import (
	"context"
	"fmt"

	"github.com/tochemey/goakt/v3/actor"
	"github.com/tochemey/goakt/v3/log"
)

// systemName names the relay's actor system.
const systemName = "agent-relay"

// NewLiveTrafficHub starts a local actor system (no remoting, no cluster, no
// network listener) with the hub actor, and stops it when ctx ends.
func NewLiveTrafficHub(ctx context.Context) (*Hub, error) {
	system, err := startSystem(ctx)
	if err != nil {
		return nil, err
	}
	hub, err := system.Spawn(ctx, "traffic-hub", newHubActor(), actor.WithLongLived())
	if err != nil {
		_ = system.Stop(context.WithoutCancel(ctx))
		return nil, fmt.Errorf("start live traffic hub: %w", err)
	}
	go stopWhenDone(ctx, system)
	return &Hub{system: system, hub: hub}, nil
}

// startSystem creates and starts the actor system with GoAkt's own logging
// turned off; the relay reports its own errors.
func startSystem(ctx context.Context) (actor.ActorSystem, error) {
	system, err := actor.NewActorSystem(systemName, actor.WithLogger(log.DiscardLogger))
	if err != nil {
		return nil, fmt.Errorf("create actor system: %w", err)
	}
	if err := system.Start(ctx); err != nil {
		return nil, fmt.Errorf("start actor system: %w", err)
	}
	return system, nil
}

// stopWhenDone stops the system, and with it every viewer stream, once ctx
// ends.
func stopWhenDone(ctx context.Context, system actor.ActorSystem) {
	<-ctx.Done()
	_ = system.Stop(context.WithoutCancel(ctx))
}
