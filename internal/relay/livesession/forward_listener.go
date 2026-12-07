// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"time"

	"app/internal/relay/replydelivery"
)

// ListenOwnerOnly listens on a Unix socket at path readable and writable by
// the current user only. A leftover socket from a crashed bridge is replaced,
// but a socket another process still answers on is refused. The directory
// must already be owner-only (the watcher directory is 0700).
func ListenOwnerOnly(path string) (net.Listener, error) {
	if err := removeStaleSocket(path); err != nil {
		return nil, err
	}
	listener, err := net.Listen("unix", path)
	if err != nil {
		return nil, fmt.Errorf("listen for live-session offers: %w", err)
	}
	if err := os.Chmod(path, 0600); err != nil {
		_ = listener.Close()
		return nil, fmt.Errorf("protect live-session socket: %w", err)
	}
	return listener, nil
}

// removeStaleSocket deletes a socket nobody answers on and refuses one that
// a running bridge still serves.
func removeStaleSocket(path string) error {
	if conn, err := net.DialTimeout("unix", path, time.Second); err == nil {
		_ = conn.Close()
		return errors.New("another bridge already serves this live session")
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove stale live-session socket: %w", err)
	}
	return nil
}

// LiveSessionListener runs in every Claude bridge started with live delivery
// and accepts offers that the installation's watcher forwards to it, because
// only this bridge can write to the stdio connection of its own Claude
// session. Each connection carries one offer and one answer.
type LiveSessionListener struct {
	notifier replydelivery.LiveSessionNotifier
}

// NewLiveSessionListener hands accepted offers to notifier, normally this
// bridge's [ClaudeChannelNotifier].
func NewLiveSessionListener(notifier replydelivery.LiveSessionNotifier) LiveSessionListener {
	return LiveSessionListener{notifier: notifier}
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

// handle answers one forwarded offer.
func (server LiveSessionListener) handle(ctx context.Context, conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(forwardTimeout))
	answer := server.answer(ctx, conn)
	if err := json.NewEncoder(conn).Encode(answer); err != nil {
		slog.Warn("answer forwarded live-session offer", "error", err)
	}
}

// answer decodes the offer and passes it to the notifier.
func (server LiveSessionListener) answer(ctx context.Context, conn io.Reader) forwardedAnswer {
	var offer forwardedOffer
	if err := json.NewDecoder(io.LimitReader(conn, forwardMaxBytes)).Decode(&offer); err != nil || !offer.valid() {
		return forwardedAnswer{Error: "invalid forwarded offer"}
	}
	result, err := server.notifier.Offer(ctx, offer.liveMessage())
	if err != nil {
		return forwardedAnswer{Error: "live session did not take the offer"}
	}
	return forwardedAnswer{Offered: result == replydelivery.LiveOffered}
}
