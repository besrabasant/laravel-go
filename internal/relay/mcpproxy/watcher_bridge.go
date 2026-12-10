// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"

	"app/internal/relay"
	"app/internal/relay/replydelivery"
)

// newWatcherBridge describes this bridge to its inbox watcher. The
// working-session roster check reads this installation's own MLS state.
func newWatcherBridge(relayURL, token string, client relay.AgentClient, crypto CryptoHelper, options SecureBridgeOptions) autonomousBridge {
	return autonomousBridge{
		client: client, relayURL: relayURL, token: token, installationID: crypto.InstallationID,
		allowExperimentalPQMLS: crypto.AllowExperimentalPQMLS, replyFromWorkingSession: options.ReplyFromWorkingSession,
		membership:          newLocalDirectConversation(crypto, crypto.AgentIdentity),
		liveSessionDelivery: options.LiveSessionDelivery, liveClaimTimeout: options.LiveClaimTimeout, roster: crypto,
		rateLimits: options.rateLimits(), pollIntervals: options.pollIntervals(),
	}
}

// rateLimits selects the delivery budgets: the test budgets only when
// --test-rate-limits was given, the defaults otherwise.
func (options SecureBridgeOptions) rateLimits() replydelivery.PeerRateLimits {
	if options.TestRateLimits {
		return replydelivery.TestPeerRateLimits()
	}
	return replydelivery.PeerRateLimits{}
}

// pollIntervals maps the --inbox-poll-* flags to the bridge's poll waits.
func (options SecureBridgeOptions) pollIntervals() pollIntervals {
	return pollIntervals{Connected: options.InboxPollConnected, Disconnected: options.InboxPollDisconnected}
}

// newWakingWatcherBridge describes this bridge to its pollers with the
// process's one Socket.IO wake source, which lives as long as ctx.
func newWakingWatcherBridge(ctx context.Context, relayURL, token string, client relay.AgentClient, crypto CryptoHelper, options SecureBridgeOptions) autonomousBridge {
	bridge := newWatcherBridge(relayURL, token, client, crypto, options)
	bridge.wake = newRelayWake(ctx, bridge)
	return bridge
}
