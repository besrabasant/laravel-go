// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"log/slog"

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
// looks on each relay wake event, and otherwise at the bridge's poll
// interval for the wake socket's current state.
func startSessionOfferPoller(ctx context.Context, remote *mcp.ClientSession, bridge autonomousBridge) {
	sink := routedOfferSinkFor(bridge)
	if sink == nil || autonomousWorkerDisabled() {
		return
	}
	poller := &sessionOfferPoller{
		inbox: mcpRoutedInbox{remote: remote}, sink: sink, offered: map[int64]offerKind{},
		wake: bridge.wake, wakeups: bridge.wake.Subscribe(), intervals: bridge.pollIntervals,
	}
	go poller.run(ctx)
}

// wait returns after a wake event or the interval, false once ctx ends.
func (poller *sessionOfferPoller) wait(ctx context.Context) bool {
	return waitForPoll(ctx, poller.wake, poller.wakeups, poller.intervals)
}
