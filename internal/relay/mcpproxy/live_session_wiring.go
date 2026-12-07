// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"app/internal/relay/replydelivery"
)

// liveMessageBodies returns the in-memory text cache for live pushes, or nil
// when live-session delivery is off, so no decrypted text is kept then.
func liveMessageBodies(bridge autonomousBridge) *messageBodies {
	if !bridge.liveSessionDelivery {
		return nil
	}
	return newMessageBodies()
}

// withLiveDeliveryPorts adds the live-session ports only when the user
// enabled --live-session-delivery. The direct-conversation check reuses the
// local MLS roster, as for forks.
func withLiveDeliveryPorts(ports replydelivery.ReplyDeliveryPorts, bridge autonomousBridge, files autonomousWatcherFiles, bodies *messageBodies) replydelivery.ReplyDeliveryPorts {
	if !bridge.liveSessionDelivery {
		return ports
	}
	store := LiveSessionFile{path: files.liveSessionPath, provider: bridge.client}
	ports.Membership = bridge.membership
	ports.Live = &replydelivery.LiveDeliveryPorts{
		Sessions: store, Reader: inboxLiveMessages{bodies: bodies, pins: bridge.roster},
		Notifier: registeredLiveNotifier{store: store, files: files}, ClaimTimeout: bridge.liveClaimTimeout,
	}
	return ports
}
