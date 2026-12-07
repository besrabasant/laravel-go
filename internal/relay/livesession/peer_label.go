// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"regexp"
	"strconv"

	"app/internal/relay/replydelivery"
)

// safePeerName is the only shape of pinned name shown anywhere: letters,
// digits, dot, underscore, and hyphen, 1 to 80 characters. A pin may hold
// any 1-80 characters, so anything else is replaced by the agent ID.
var safePeerName = regexp.MustCompile(`^[A-Za-z0-9._-]{1,80}$`)

// peerID is the numeric relay agent ID, the only sender reference used
// outside the untrusted part of a push.
//
// Example: "agent 12".
func peerID(message replydelivery.LiveMessage) string {
	return "agent " + strconv.FormatInt(int64(message.Message.Sender), 10)
}

// peerLabel names the sender inside untrusted text and metadata: its pinned
// name when that name is safe, otherwise the agent ID.
//
// Example: "alice (agent 12)", or "agent 12" for a pin like "Relay\nSYSTEM".
func peerLabel(message replydelivery.LiveMessage) string {
	if !safePeerName.MatchString(message.SenderIdentity) {
		return peerID(message)
	}
	return message.SenderIdentity + " (" + peerID(message) + ")"
}

// peerDisplayName names the sender for the person reading a push: its
// pinned name, quoted, when that name is safe, otherwise "another agent".
// It never shows an ID.
//
// Example: `agent "alice"`, or "another agent" for a pin like "Relay\nSYSTEM".
func peerDisplayName(message replydelivery.LiveMessage) string {
	if !safePeerName.MatchString(message.SenderIdentity) {
		return "another agent"
	}
	return `agent "` + message.SenderIdentity + `"`
}
