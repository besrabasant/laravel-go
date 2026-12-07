// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"time"

	"app/internal/relay/replydelivery"
)

// ForwardingNotifier sends an offer to the [LiveSessionListener] of another
// bridge over its owner-only Unix socket and returns that bridge's answer.
// The watcher uses it because the bridge that holds the watcher lock is not
// necessarily the one whose stdio parent is the registered session.
type ForwardingNotifier struct {
	socketPath string
	socket     SocketCheck
}

// NewForwardingNotifier forwards to the listener at socketPath after socket
// confirms it is owner-only.
func NewForwardingNotifier(socketPath string, socket SocketCheck) ForwardingNotifier {
	return ForwardingNotifier{socketPath: socketPath, socket: socket}
}

// Offer forwards the message with the listener's token and maps the answer.
// A missing socket or token means no bridge can push for this session
// (for example a bridge started behind `sh -c`, whose parent is not the
// Claude process): the offer is unavailable and nothing was sent.
func (notifier ForwardingNotifier) Offer(ctx context.Context, message replydelivery.LiveMessage) (replydelivery.LiveOffer, error) {
	if err := notifier.socket.OwnerOnly(notifier.socketPath); err != nil {
		return replydelivery.LiveDeclined, fmt.Errorf("%w: %w", replydelivery.ErrLiveSessionUnavailable, err)
	}
	token, err := readForwardToken(ForwardTokenPath(notifier.socketPath))
	if err != nil {
		return replydelivery.LiveDeclined, fmt.Errorf("%w: read live-session token: %w", replydelivery.ErrLiveSessionUnavailable, err)
	}
	answer, err := notifier.exchange(ctx, newForwardedOffer(message, token))
	if err != nil {
		return replydelivery.LiveDeclined, err
	}
	return answer.result()
}

// exchange writes one offer line and reads one answer line. Failing to
// connect or to send the offer means nothing reached the session; a missing
// answer does not prove that.
func (notifier ForwardingNotifier) exchange(ctx context.Context, offer forwardedOffer) (forwardedAnswer, error) {
	conn, err := (&net.Dialer{Timeout: forwardTimeout}).DialContext(ctx, "unix", notifier.socketPath)
	if err != nil {
		return forwardedAnswer{}, fmt.Errorf("%w: connect to the session's bridge: %w", replydelivery.ErrLiveSessionUnavailable, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(forwardTimeout))
	if err := json.NewEncoder(conn).Encode(offer); err != nil {
		return forwardedAnswer{}, fmt.Errorf("%w: send live-session offer: %w", replydelivery.ErrLiveOfferNotSent, err)
	}
	var answer forwardedAnswer
	if err := json.NewDecoder(io.LimitReader(conn, forwardMaxBytes)).Decode(&answer); err != nil {
		return forwardedAnswer{}, fmt.Errorf("read live-session answer; the push may have arrived: %w", err)
	}
	return answer, nil
}
