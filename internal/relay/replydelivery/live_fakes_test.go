// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import (
	"context"
	"errors"
	"fmt"
)

// fakeLiveSessions returns a scripted live registration or lookup error.
type fakeLiveSessions struct {
	session LiveSession
	err     error
}

// CurrentLiveSession returns the scripted registration.
func (sessions fakeLiveSessions) CurrentLiveSession() (LiveSession, error) {
	return sessions.session, sessions.err
}

// fakeLiveReader returns a fixed body for any message, or a scripted error.
type fakeLiveReader struct{ err error }

// ReadLiveMessage attaches the fixed body and sender name.
func (reader fakeLiveReader) ReadLiveMessage(_ context.Context, message Message) (LiveMessage, error) {
	return LiveMessage{Message: message, SenderIdentity: "alice", Body: "status?"}, reader.err
}

// fakeLiveNotifier records offers and answers with a scripted offer or
// error; with acknowledge set it removes the message from the inbox the way
// the open session would once it handled the push.
type fakeLiveNotifier struct {
	inbox       *fakeInbox
	answer      LiveOffer
	err         error
	acknowledge bool
	offers      []LiveMessage
	// onOffer, when set, runs as the session receives the offer.
	onOffer func()
}

// Offer records the message and simulates the session's effect.
func (notifier *fakeLiveNotifier) Offer(_ context.Context, message LiveMessage) (LiveOffer, error) {
	notifier.offers = append(notifier.offers, message)
	if notifier.onOffer != nil {
		notifier.onOffer()
	}
	if notifier.acknowledge {
		notifier.inbox.acknowledge(message.Message.ID)
	}
	return notifier.answer, notifier.err
}

// errLiveSocket is a scripted notifier failure before anything was sent.
var errLiveSocket = fmt.Errorf("live session socket refused the connection: %w", ErrLiveOfferNotSent)

// errLiveReplyLost is a scripted failure after the offer may have been sent.
var errLiveReplyLost = errors.New("no reply after the offer was written")

// enableLive wires live delivery with a registration naming [allowedPeer],
// a direct conversation, and a notifier that accepts offers.
func (harness *deliveryHarness) enableLive() *fakeLiveNotifier {
	notifier := &fakeLiveNotifier{inbox: harness.inbox, answer: LiveOffered}
	harness.membership = &fakeMembership{direct: true}
	harness.senders = &fakeSenders{proven: true}
	harness.live = &LiveDeliveryPorts{
		Sessions: fakeLiveSessions{session: LiveSession{AllowedPeers: PeerAllowlist{allowedPeer}}},
		Reader:   fakeLiveReader{}, Notifier: notifier,
	}
	return notifier
}
