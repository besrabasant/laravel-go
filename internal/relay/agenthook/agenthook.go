// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Package agenthook decides what an agent's lifecycle hooks tell the agent
// about Agent Relay: at session start, how to watch for messages; before a
// model call, which offered messages are new; before stopping, whether a
// message or a stopped watcher needs attention first. It holds no message
// text: offers carry only the sender's safe name.
package agenthook

import "time"

// Offer is one message offered to the session, as the offer file records it.
type Offer struct {
	MessageID int64
	Sender    string // Safe display name, with the claimed session label.
	OfferedAt time.Time
}

// Offers lists recent offers. Adapter: the installation's offer file.
type Offers interface {
	Recent() ([]Offer, error)
}

// Announced remembers which offers the hooks already told the agent about,
// so an injected notice, which stays in the conversation, is given once.
type Announced interface {
	Seen(messageID int64) bool
	Mark(messageIDs []int64) error
}

// Watcher reports whether the session's watch command is running.
type Watcher interface {
	Watching() bool
}

// Clock tells the time.
type Clock interface {
	Now() time.Time
}

// offerLifetime is how long an offer can still be claimed before a
// background turn takes the message (the relay's claim timeout).
const offerLifetime = 3 * time.Minute
