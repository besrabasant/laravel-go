// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"app/internal/relay/replydelivery"
)

// inboxListingFor returns the in-memory inbox listing that proves senders
// for forks and live pushes, keeping message text only with live-session
// delivery. It is nil when neither is enabled, so nothing is kept then.
func inboxListingFor(bridge autonomousBridge) *inboxListing {
	if !bridge.liveSessionDelivery && !bridge.replyFromWorkingSession {
		return nil
	}
	return newInboxListing(bridge.liveSessionDelivery)
}

// withSenderProof adds the direct-conversation check and the MLS sender
// proof that forks and live pushes both require.
func withSenderProof(ports replydelivery.ReplyDeliveryPorts, bridge autonomousBridge, listing *inboxListing) replydelivery.ReplyDeliveryPorts {
	ports.Membership = bridge.membership
	ports.Senders = mlsSenderCheck{listing: listing, pins: bridge.roster}
	return ports
}

// withLiveDeliveryPorts adds the live-session ports only when the user
// enabled --live-session-delivery.
func withLiveDeliveryPorts(ports replydelivery.ReplyDeliveryPorts, bridge autonomousBridge, files autonomousWatcherFiles, listing *inboxListing) replydelivery.ReplyDeliveryPorts {
	if !bridge.liveSessionDelivery {
		return ports
	}
	store := LiveSessionFile{path: files.liveSessionPath, provider: bridge.client}
	ports = withSenderProof(ports, bridge, listing)
	ports.Live = &replydelivery.LiveDeliveryPorts{
		Sessions: store, Reader: inboxLiveMessages{listing: listing, pins: bridge.roster},
		Notifier:     registeredLiveNotifier{store: store, files: files, unprotected: DeliverySettingsFile{path: files.deliverySettingsPath}},
		ClaimTimeout: bridge.liveClaimTimeout,
	}
	return ports
}
