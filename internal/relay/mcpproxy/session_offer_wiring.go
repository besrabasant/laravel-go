// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"log/slog"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// run polls until ctx ends.
func (poller *sessionOfferPoller) run(ctx context.Context) {
	for poller.wait(ctx) {
		if credential := ownSession.Load(); credential != nil && credential.ProviderKey != "" {
			if err := poller.poll(ctx, credential); err != nil {
				slog.Debug("look for messages routed to this window", "error", err)
			}
		}
	}
}

// startSessionOfferPoller runs the poller in Claude and Codex bridges. It
// looks on each relay wake event, and at the latest every minute; without
// wake events, every five seconds.
func startSessionOfferPoller(ctx context.Context, remote *mcp.ClientSession, bridge autonomousBridge) {
	sink := routedOfferSinkFor(bridge)
	if sink == nil || autonomousWorkerDisabled() {
		return
	}
	poller := &sessionOfferPoller{
		inbox: mcpRoutedInbox{remote: remote}, sink: sink, offered: map[int64]offerKind{},
		wakeups: make(chan struct{}, 1), interval: sessionOfferInterval,
	}
	if _, err := connectAutonomousWakeClient(ctx, bridge, poller.wakeups); err == nil {
		poller.interval = sessionOfferFallback
	}
	go poller.run(ctx)
}

// wait returns after a wake event or the interval, false once ctx ends.
func (poller *sessionOfferPoller) wait(ctx context.Context) bool {
	timer := time.NewTimer(poller.interval)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-poller.wakeups:
	case <-timer.C:
	}
	return true
}
