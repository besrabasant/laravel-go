// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"time"

	"app/internal/relay/replydelivery"
)

// LiveSessionListener runs in every Claude bridge started with live delivery
// and accepts offers that the installation's watcher forwards to it, because
// only this bridge can write to the stdio connection of its own Claude
// session. Each connection carries one offer and one answer. A connection
// must come from the current user (SO_PEERCRED on Linux) and the offer must
// carry this listener's token.
type LiveSessionListener struct {
	notifier LiveChannelSink
	token    ForwardToken
}

// NewLiveSessionListener hands accepted offers and notes to notifier,
// normally this bridge's [ClaudeChannelNotifier], when they carry token.
func NewLiveSessionListener(notifier LiveChannelSink, token ForwardToken) LiveSessionListener {
	return LiveSessionListener{notifier: notifier, token: token}
}

// Serve accepts connections until ctx ends, then closes listener.
func (server LiveSessionListener) Serve(ctx context.Context, listener net.Listener) {
	go func() {
		<-ctx.Done()
		_ = listener.Close()
	}()
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		go server.handle(ctx, conn)
	}
}

// handle answers one forwarded offer from the current user.
func (server LiveSessionListener) handle(ctx context.Context, conn net.Conn) {
	defer conn.Close()
	if err := checkPeerCredentials(conn); err != nil {
		slog.Warn("refuse live-session connection", "error", err)
		return
	}
	_ = conn.SetDeadline(time.Now().Add(forwardTimeout))
	answer := server.answer(ctx, conn)
	if err := json.NewEncoder(conn).Encode(answer); err != nil {
		slog.Warn("answer forwarded live-session offer", "error", err)
	}
}

// answer decodes and authenticates the offer, then passes it to the
// notifier within [forwardNotifyTimeout].
func (server LiveSessionListener) answer(ctx context.Context, conn io.Reader) forwardedAnswer {
	var offer forwardedOffer
	if err := json.NewDecoder(io.LimitReader(conn, forwardMaxBytes)).Decode(&offer); err != nil || !offer.validFrame() || !server.token.matches(offer.Token) {
		return forwardedAnswer{Status: forwardRefused}
	}
	ctx, cancel := context.WithTimeout(ctx, forwardNotifyTimeout)
	defer cancel()
	if offer.Kind == forwardKindNote {
		return forwardedAnswer{Status: noteStatus(server.notifier.WriteNote(ctx, offer.Note))}
	}
	return forwardedAnswer{Status: statusFor(server.notifier.Offer(ctx, offer.liveMessage()))}
}

// statusFor maps the session notifier's result to the wire status.
func statusFor(offer replydelivery.LiveOffer, err error) forwardStatus {
	switch {
	case errors.Is(err, replydelivery.ErrLiveSessionUnavailable):
		return forwardUnavailable
	case errors.Is(err, replydelivery.ErrLiveOfferNotSent):
		return forwardNotSent
	case err != nil:
		return forwardUncertain
	case offer == replydelivery.LiveOffered:
		return forwardOffered
	}
	return forwardDeclined
}
