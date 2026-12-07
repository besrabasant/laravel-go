// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"context"
	"errors"
	"fmt"
	"time"

	"app/internal/relay/replydelivery"
)

// codexOfferTimeout bounds one connect, initialize, and turn/start exchange.
const codexOfferTimeout = 15 * time.Second

// codexContextKey is the additionalContext source key the relay owns. Codex
// replaces the thread's whole additionalContext set with each turn/start
// that carries one, so a push replaces earlier relay context.
const codexContextKey = "agent-relay"

// AppServerConnection is one JSON-RPC session with the Codex app-server.
// Call waits for the response to its request and decodes the result into
// result (which may be nil); a JSON-RPC error is returned as an error.
type AppServerConnection interface {
	Call(ctx context.Context, method string, params, result any) error
	Notify(ctx context.Context, method string, params any) error
	Close() error
}

// AppServerDialer opens an [AppServerConnection] on a Unix socket. Adapter:
// [WebSocketAppServerDialer].
type AppServerDialer interface {
	Dial(ctx context.Context, socketPath string) (AppServerConnection, error)
}

// CodexAppServerNotifier pushes a relay message into a registered Codex
// thread through the app-server daemon. EXPERIMENTAL: the app-server API is
// experimental, and whether the Codex UI shows a turn started by another
// client is not verified.
//
// It uses turn/start rather than thread/queue/add: only turn/start accepts
// additionalContext, so the peer text travels as {kind:"untrusted"} context
// instead of as the user's own words, and Codex documents that a turn/start
// on a thread with an active turn steers that turn instead of failing. The
// user input is only [HandlingNotice]. The thread's own approval policy
// governs any action the turn takes, and a thread that is not loaded, runs
// with approval policy "never", or has a reviewer other than the user is
// refused before turn/start (read with thread/resume, which overrides
// nothing; UNVERIFIED against a live daemon).
//
// Approvals are UNVERIFIED: the app-server sends approval requests as server
// requests, and its schema does not say whether they go to the connection
// that started the turn or to every client following the thread. The relay
// closes its connection right after turn/start on purpose: it must never
// answer an approval, and an open relay connection could only leave such a
// request unanswered. If Codex routes approvals to the starting connection
// only, a closed connection can make an action that needs approval fail;
// that fails safe (nothing runs unapproved) but may cut the turn short.
type CodexAppServerNotifier struct {
	dialer AppServerDialer
	target CodexTarget
	socket SocketCheck
}

// NewCodexAppServerNotifier pushes to target through dialer after socket
// confirms the socket is owner-only.
func NewCodexAppServerNotifier(dialer AppServerDialer, target CodexTarget, socket SocketCheck) CodexAppServerNotifier {
	return CodexAppServerNotifier{dialer: dialer, target: target, socket: socket}
}

// Offer connects, initializes, and starts (or steers) a turn on the thread.
// Failures before turn/start is written, and a turn/start the daemon
// rejected, are marked as not sent; any other failure may follow a started
// turn, so the core keeps the claim window instead of racing it.
func (notifier CodexAppServerNotifier) Offer(ctx context.Context, message replydelivery.LiveMessage) (replydelivery.LiveOffer, error) {
	if !notifier.target.Valid() {
		return replydelivery.LiveDeclined, fmt.Errorf("%w: Codex live-session target is incomplete", replydelivery.ErrLiveSessionUnavailable)
	}
	if err := notifier.socket.OwnerOnly(notifier.target.SocketPath); err != nil {
		return replydelivery.LiveDeclined, fmt.Errorf("%w: %w", replydelivery.ErrLiveSessionUnavailable, err)
	}
	ctx, cancel := context.WithTimeout(ctx, codexOfferTimeout)
	defer cancel()
	if err := notifier.push(ctx, message); err != nil {
		return replydelivery.LiveDeclined, err
	}
	return replydelivery.LiveOffered, nil
}

// push runs the exchange on one connection and always closes it: initialize,
// the open-and-attended thread check, then turn/start.
func (notifier CodexAppServerNotifier) push(ctx context.Context, message replydelivery.LiveMessage) error {
	conn, err := notifier.dialer.Dial(ctx, notifier.target.SocketPath)
	if err != nil {
		return fmt.Errorf("%w: connect to the Codex app-server: %w", replydelivery.ErrLiveSessionUnavailable, err)
	}
	defer conn.Close()
	if err := initializeAppServer(ctx, conn); err != nil {
		return fmt.Errorf("%w: %w", replydelivery.ErrLiveOfferNotSent, err)
	}
	if err := requireAttendedThread(ctx, conn, notifier.target.Thread); err != nil {
		return err
	}
	return startTurn(ctx, conn, codexTurnParams(notifier.target.Thread, message))
}

// initializeAppServer runs the initialize handshake.
func initializeAppServer(ctx context.Context, conn AppServerConnection) error {
	if err := conn.Call(ctx, "initialize", codexInitializeParams(), nil); err != nil {
		return fmt.Errorf("initialize Codex app-server session: %w", err)
	}
	if err := conn.Notify(ctx, "initialized", nil); err != nil {
		return fmt.Errorf("finish Codex app-server initialize: %w", err)
	}
	return nil
}

// startTurn sends turn/start. Only a JSON-RPC error reply proves the turn
// did not start; a failed write or a missing reply may follow a started turn.
func startTurn(ctx context.Context, conn AppServerConnection, params codexTurnStart) error {
	err := conn.Call(ctx, "turn/start", params, nil)
	var rejected AppServerError
	if errors.As(err, &rejected) {
		return fmt.Errorf("%w: %w", replydelivery.ErrLiveOfferNotSent, err)
	}
	if err != nil {
		return fmt.Errorf("start Codex turn, outcome unknown: %w", err)
	}
	return nil
}
