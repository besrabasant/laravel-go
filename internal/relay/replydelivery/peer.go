// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import (
	"errors"
	"slices"
	"strconv"
)

// PeerID is the relay agent ID of a message sender: the numeric `id` that
// the peer's own who_am_i returns, the `sender_id` on its relay messages,
// and the `agent_id` of its local pin. The relay assigns it from the
// sender's bearer token; names are not used because they are not what the
// inbox reports.
type PeerID int64

// ParsePeerID accepts a positive decimal relay agent ID.
//
// Example:
//
//	peer, err := replydelivery.ParsePeerID("12")
func ParsePeerID(raw string) (PeerID, error) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("peer must be a positive relay agent ID such as 12 (the id from that agent's who_am_i)")
	}
	return PeerID(id), nil
}

// PeerAllowlist is the set of peers, named by the user at registration,
// whose messages may be answered from a fork of the working session. Any
// other sender gets a fresh turn.
type PeerAllowlist []PeerID

// Contains reports whether the sender was named at registration. The zero
// PeerID (sender unknown) is never allowed.
func (peers PeerAllowlist) Contains(sender PeerID) bool {
	return sender > 0 && slices.Contains(peers, sender)
}

// Valid reports whether the list names at least one peer and every entry
// is a positive agent ID; an empty list would make the registration useless.
func (peers PeerAllowlist) Valid() bool {
	if len(peers) == 0 {
		return false
	}
	return !slices.ContainsFunc(peers, func(peer PeerID) bool { return peer <= 0 })
}
