// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"sync"

	"app/internal/relay/replydelivery"
)

// listedMessage is what the watcher keeps about one locally decrypted
// message of the latest inbox listing: its MLS-proven sender and, only with
// live-session delivery, its text.
type listedMessage struct {
	sender  MLSSender
	session string
	body    string
}

// inboxListing holds the latest secure inbox listing in memory only, for the
// sender proof of forks and live pushes and for the text of live pushes.
// Each listing replaces the previous one, so nothing about acknowledged
// messages lingers. A nil *inboxListing keeps nothing.
type inboxListing struct {
	keepBodies bool
	mu         sync.Mutex
	byID       map[replydelivery.MessageID]listedMessage
}

// newInboxListing returns an empty listing; keepBodies retains message text
// for live pushes.
func newInboxListing(keepBodies bool) *inboxListing {
	return &inboxListing{keepBodies: keepBodies, byID: map[replydelivery.MessageID]listedMessage{}}
}

// remember replaces the listing with the locally decrypted messages of one
// inbox read; lifecycle items and legacy plaintext are never kept.
func (listing *inboxListing) remember(messages []autonomousMessage) {
	if listing == nil {
		return
	}
	latest := make(map[replydelivery.MessageID]listedMessage, len(messages))
	for _, message := range messages {
		if message.Protocol == decryptedMLSProtocol {
			latest[replydelivery.MessageID(message.ID)] = listing.entry(message)
		}
	}
	listing.mu.Lock()
	listing.byID = latest
	listing.mu.Unlock()
}

// entry keeps the sender, and the text only when live pushes need it.
func (listing *inboxListing) entry(message autonomousMessage) listedMessage {
	entry := listedMessage{sender: MLSSender{Identity: message.SenderIdentity, Fingerprint: message.SenderFingerprint}, session: message.SenderSession}
	if listing.keepBodies {
		entry.body = message.Body
	}
	return entry
}

// message returns one message of the latest listing.
func (listing *inboxListing) message(id replydelivery.MessageID) (listedMessage, bool) {
	listing.mu.Lock()
	defer listing.mu.Unlock()
	entry, found := listing.byID[id]
	return entry, found
}
