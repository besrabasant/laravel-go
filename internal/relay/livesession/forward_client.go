// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"context"
	"encoding/json"
	"errors"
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

// Offer forwards the message and maps the answer. A refused or failed
// exchange is an error, so the core falls back to a background turn.
func (notifier ForwardingNotifier) Offer(ctx context.Context, message replydelivery.LiveMessage) (replydelivery.LiveOffer, error) {
	if err := notifier.socket.OwnerOnly(notifier.socketPath); err != nil {
		return replydelivery.LiveDeclined, err
	}
	answer, err := notifier.exchange(ctx, newForwardedOffer(message))
	if err != nil {
		return replydelivery.LiveDeclined, fmt.Errorf("forward live-session offer: %w", err)
	}
	if answer.Error != "" {
		return replydelivery.LiveDeclined, errors.New(answer.Error)
	}
	if !answer.Offered {
		return replydelivery.LiveDeclined, nil
	}
	return replydelivery.LiveOffered, nil
}

// exchange writes one offer line and reads one answer line.
func (notifier ForwardingNotifier) exchange(ctx context.Context, offer forwardedOffer) (forwardedAnswer, error) {
	conn, err := (&net.Dialer{Timeout: forwardTimeout}).DialContext(ctx, "unix", notifier.socketPath)
	if err != nil {
		return forwardedAnswer{}, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(forwardTimeout))
	if err := json.NewEncoder(conn).Encode(offer); err != nil {
		return forwardedAnswer{}, err
	}
	var answer forwardedAnswer
	err = json.NewDecoder(io.LimitReader(conn, forwardMaxBytes)).Decode(&answer)
	return answer, err
}
