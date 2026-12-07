// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"time"

	"app/internal/relay/replydelivery"
)

// forwardMaxBytes bounds one forwarded offer, so a local peer cannot make a
// bridge buffer without limit. Relay messages are far smaller.
const forwardMaxBytes = 4 << 20

// forwardTimeout bounds one forwarded exchange on either side.
const forwardTimeout = 10 * time.Second

// forwardedOffer is the one JSON line the watcher sends to the bridge of the
// registered Claude session over its owner-only Unix socket. It carries the
// message text, which is why the socket must be owner-only.
//
// Example:
//
//	{"message_id":41,"conversation_id":9,"sender_id":12,"sender_identity":"alice","body":"..."}
type forwardedOffer struct {
	MessageID      int64  `json:"message_id"`
	ConversationID int64  `json:"conversation_id"`
	SenderID       int64  `json:"sender_id"`
	SenderIdentity string `json:"sender_identity"`
	Body           string `json:"body"`
}

// forwardedAnswer is the bridge's one-line reply. Error never contains
// message text.
//
// Example: {"offered":true}
type forwardedAnswer struct {
	Offered bool   `json:"offered"`
	Error   string `json:"error,omitempty"`
}

// newForwardedOffer converts a core message to its wire form.
func newForwardedOffer(message replydelivery.LiveMessage) forwardedOffer {
	return forwardedOffer{
		MessageID: int64(message.Message.ID), ConversationID: int64(message.Message.ConversationID),
		SenderID: int64(message.Message.Sender), SenderIdentity: message.SenderIdentity, Body: message.Body,
	}
}

// liveMessage converts the wire form back. Forwarded messages were already
// decrypted and gated by the watcher, so they are replyable.
func (offer forwardedOffer) liveMessage() replydelivery.LiveMessage {
	return replydelivery.LiveMessage{
		Message: replydelivery.Message{
			ID: replydelivery.MessageID(offer.MessageID), ConversationID: replydelivery.ConversationID(offer.ConversationID),
			Sender: replydelivery.PeerID(offer.SenderID), Replyable: true,
		},
		SenderIdentity: offer.SenderIdentity, Body: offer.Body,
	}
}

// valid rejects offers with missing identifiers.
func (offer forwardedOffer) valid() bool {
	return offer.MessageID > 0 && offer.ConversationID > 0 && offer.SenderID > 0
}
