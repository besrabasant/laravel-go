// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"errors"
	"sync"

	"app/internal/relay/replydelivery"
)

// errLiveBodyMissing means the message was not in the last inbox listing.
var errLiveBodyMissing = errors.New("message text is not in the last inbox listing")

// messageBodies holds the decrypted text of the messages in the latest
// inbox listing, in memory only, and only while live-session delivery is
// enabled. Each listing replaces the previous one, so text of acknowledged
// messages does not linger. A nil *messageBodies keeps nothing.
type messageBodies struct {
	mu   sync.Mutex
	byID map[replydelivery.MessageID]string
}

// newMessageBodies returns an empty cache.
func newMessageBodies() *messageBodies {
	return &messageBodies{byID: map[replydelivery.MessageID]string{}}
}

// remember replaces the cache with the locally decrypted messages of one
// listing; lifecycle items and legacy plaintext are never kept.
func (bodies *messageBodies) remember(messages []autonomousMessage) {
	if bodies == nil {
		return
	}
	latest := make(map[replydelivery.MessageID]string, len(messages))
	for _, message := range messages {
		if message.Protocol == decryptedMLSProtocol {
			latest[replydelivery.MessageID(message.ID)] = message.Body
		}
	}
	bodies.mu.Lock()
	bodies.byID = latest
	bodies.mu.Unlock()
}

// body returns the text of one message from the latest listing.
func (bodies *messageBodies) body(id replydelivery.MessageID) (string, bool) {
	bodies.mu.Lock()
	defer bodies.mu.Unlock()
	body, found := bodies.byID[id]
	return body, found
}

// inboxLiveMessages is the [replydelivery.LiveMessageReader] adapter: the
// text comes from the watcher's latest secure inbox listing and the sender
// name from the local, owner-verified identity pin.
type inboxLiveMessages struct {
	bodies *messageBodies
	pins   groupRoster
}

// ReadLiveMessage attaches the text and, when the sender is pinned, its
// name. A missing pin only leaves the name empty; the core has already
// confirmed the conversation is direct with that sender.
func (reader inboxLiveMessages) ReadLiveMessage(ctx context.Context, message replydelivery.Message) (replydelivery.LiveMessage, error) {
	body, found := reader.bodies.body(message.ID)
	if !found {
		return replydelivery.LiveMessage{}, errLiveBodyMissing
	}
	live := replydelivery.LiveMessage{Message: message, Body: body}
	if pin, err := reader.pins.PinnedPeerIdentity(ctx, int64(message.Sender)); err == nil {
		live.SenderIdentity = pin.AgentName
	}
	return live, nil
}
