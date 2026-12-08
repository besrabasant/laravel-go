// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import "app/internal/relay/replydelivery"

// withOpenSessionFirstPorts adds the ports of open-session-first delivery.
// They are always wired, and their defaults keep today's behaviour: with no
// delivery settings file every turn is relay-only, the conversation lock is
// never contended by a single watcher, and notes are left only after live
// delivery considered a message. Full turns need the MLS sender proof and
// the direct-conversation check, so those are added too.
func withOpenSessionFirstPorts(ports replydelivery.ReplyDeliveryPorts, bridge autonomousBridge, files autonomousWatcherFiles, listing *inboxListing) replydelivery.ReplyDeliveryPorts {
	ports = withSenderProof(ports, bridge, listing)
	ports.Background = DeliverySettingsFile{path: files.deliverySettingsPath}
	ports.ConversationLocks = newConversationFileLocks(files)
	ports.Notes = newSessionNoteDispatcher(bridge, files)
	if launcher, supported := newFullAgentLauncher(bridge, files); supported {
		ports.FullLauncher = launcher
	}
	return ports
}
