// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"fmt"
	"time"

	"app/internal/relay/replydelivery"
)

// forwardMaxBytes bounds one forwarded offer, so a local peer cannot make a
// bridge buffer without limit. Relay messages are far smaller.
const forwardMaxBytes = 4 << 20

// forwardTimeout bounds one forwarded exchange on the watcher's side.
const forwardTimeout = 10 * time.Second

// forwardNotifyTimeout bounds the bridge's write into its session. It is
// shorter than [forwardTimeout], so the bridge answers before the watcher
// gives up, and a late write cannot follow a watcher-side timeout unseen.
const forwardNotifyTimeout = forwardTimeout / 2

// forwardedOffer is the one JSON line the watcher sends to the bridge of the
// registered Claude session over its owner-only Unix socket. It carries the
// message text, which is why the socket must be owner-only, and the bridge's
// per-start token, which proves the writer could read the bridge's
// owner-only token file.
//
// Example:
//
//	{"token":"9c1e...","message_id":41,"conversation_id":9,"sender_id":12,"sender_identity":"alice","body":"..."}
type forwardedOffer struct {
	Token          string `json:"token"`
	MessageID      int64  `json:"message_id"`
	ConversationID int64  `json:"conversation_id"`
	SenderID       int64  `json:"sender_id"`
	SenderIdentity string `json:"sender_identity"`
	Body           string `json:"body"`
	// Kind is empty for an offer and [forwardKindNote] for a session note,
	// which carries Note and no message.
	Kind forwardKind `json:"kind,omitempty"`
	// Note is the note text, relay-generated and never peer text.
	Note string `json:"note,omitempty"`
}

// forwardStatus is the bridge's answer to one offer. The values separate
// "nothing was written" from "the write may have reached the session", so
// the watcher's core can decide whether a background turn may run now.
type forwardStatus string

const (
	forwardOffered     forwardStatus = "offered"     // Written to the session.
	forwardDeclined    forwardStatus = "declined"    // No session took it.
	forwardUnavailable forwardStatus = "unavailable" // Channel not usable; nothing written.
	forwardNotSent     forwardStatus = "not_sent"    // Failed before writing.
	forwardUncertain   forwardStatus = "uncertain"   // Failed while writing.
	forwardRefused     forwardStatus = "refused"     // Invalid offer or token.
)

// forwardedAnswer is the bridge's one-line reply; it never contains text.
//
// Example: {"status":"offered"}
type forwardedAnswer struct {
	Status forwardStatus `json:"status"`
}

// result maps the answer to the core's offer result and error class.
func (answer forwardedAnswer) result() (replydelivery.LiveOffer, error) {
	switch answer.Status {
	case forwardOffered:
		return replydelivery.LiveOffered, nil
	case forwardDeclined:
		return replydelivery.LiveDeclined, nil
	case forwardUnavailable:
		return replydelivery.LiveDeclined, fmt.Errorf("%w: the session's bridge cannot push", replydelivery.ErrLiveSessionUnavailable)
	case forwardNotSent, forwardRefused:
		return replydelivery.LiveDeclined, fmt.Errorf("%w: bridge answered %s", replydelivery.ErrLiveOfferNotSent, answer.Status)
	}
	return replydelivery.LiveDeclined, fmt.Errorf("bridge answered %q; the push may have arrived", answer.Status)
}

// newForwardedOffer converts a core message to its wire form.
func newForwardedOffer(message replydelivery.LiveMessage, token ForwardToken) forwardedOffer {
	return forwardedOffer{
		Token: string(token), MessageID: int64(message.Message.ID), ConversationID: int64(message.Message.ConversationID),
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
