// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
)

// relayWake is this bridge process's one Socket.IO subscription to the
// relay's inbox wake events. It fans each wake out to every subscriber (the
// inbox watcher and the window's offer poller) and tracks whether the
// socket is connected, so pollers can poll slowly only while wake events
// can actually arrive. A nil *relayWake is valid: it never wakes and
// always reports disconnected, so callers fall back to fast polling.
type relayWake struct {
	ctx     context.Context
	connect func(ctx context.Context, wake *relayWake) error
	once    sync.Once
	up      atomic.Bool
	mu      sync.Mutex
	targets []chan struct{}
}

// newRelayWake returns a wake source that connects, on its first
// subscriber, to bridge's relay for as long as ctx lives.
func newRelayWake(ctx context.Context, bridge autonomousBridge) *relayWake {
	connect := func(ctx context.Context, wake *relayWake) error {
		return connectRelayWakeClient(ctx, bridge.relayURL, bridge.token, wake)
	}
	return &relayWake{ctx: ctx, connect: connect}
}

// Subscribe returns a coalescing channel that receives a value on each
// wake event, connect and disconnect. The first call connects the socket.
func (wake *relayWake) Subscribe() <-chan struct{} {
	if wake == nil {
		return nil
	}
	target := make(chan struct{}, 1)
	wake.mu.Lock()
	wake.targets = append(wake.targets, target)
	wake.mu.Unlock()
	wake.once.Do(wake.start)
	return target
}

// Connected reports whether the socket is connected now.
func (wake *relayWake) Connected() bool {
	return wake != nil && wake.up.Load()
}

// start connects the socket; a failure leaves the source disconnected.
func (wake *relayWake) start() {
	if err := wake.connect(wake.ctx, wake); err != nil {
		slog.Warn("connect the relay's Socket.IO wake events; polling the inbox at the disconnected interval", "error", err)
	}
}

// setConnected records the socket state and wakes every subscriber, so a
// poller re-reads at once and picks the interval for the new state.
func (wake *relayWake) setConnected(connected bool) {
	wake.up.Store(connected)
	wake.signal()
}

// signal delivers one coalesced wake to each subscriber.
func (wake *relayWake) signal() {
	wake.mu.Lock()
	defer wake.mu.Unlock()
	for _, target := range wake.targets {
		signalAutonomousWake(target)
	}
}
