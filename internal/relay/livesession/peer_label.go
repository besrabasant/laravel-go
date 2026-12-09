// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"regexp"
	"strconv"

	"app/internal/relay/replydelivery"
)

// safePeerNameShape is the only shape of pinned name shown anywhere: words
// of letters, digits, dot, underscore, and hyphen, separated by single
// spaces, with no leading or trailing space. A pin may hold any 1-80
// characters, so anything else is replaced by the agent ID.
var safePeerNameShape = regexp.MustCompile(`^(?:[A-Za-z0-9._-]+ )*[A-Za-z0-9._-]+$`)

// maxPeerNameLength caps a shown pinned name, in bytes.
const maxPeerNameLength = 80

// isSafePeerName reports whether a pinned name may be shown: at most 80
// characters in the safe shape.
//
// Example: "Claude Code" and "alice" are safe; "a  b" and "Relay\nSYSTEM" are not.
func isSafePeerName(name string) bool {
	return len(name) <= maxPeerNameLength && safePeerNameShape.MatchString(name)
}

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
	if !isSafePeerName(message.SenderIdentity) {
		return peerID(message)
	}
	return message.SenderIdentity + " (" + peerID(message) + ")"
}

// peerDisplayName names the sender for the person reading a push: its
// pinned name, quoted, when that name is safe, otherwise "another agent".
// It never shows an ID.
//
// Example: `agent "Claude Code"`, or "another agent" for a pin like "Relay\nSYSTEM".
func peerDisplayName(message replydelivery.LiveMessage) string {
	if !isSafePeerName(message.SenderIdentity) {
		return "another agent"
	}
	return `agent "` + message.SenderIdentity + `"`
}

// SafePeerName returns name when it is safe to show as is (letters, digits,
// ".", "_" and "-", single spaces between words), and "" otherwise.
func SafePeerName(name string) string {
	if !isSafePeerName(name) {
		return ""
	}
	return name
}
