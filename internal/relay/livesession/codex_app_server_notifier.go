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
// experimental; the protocol below was observed on Codex 0.174.0 (JSON-RPC
// without a "jsonrpc" member, as WebSocket text frames on the daemon's Unix
// control socket).
//
// Each offer runs initialize and initialized and refuses, as unavailable,
// a thread that thread/loaded/list does not list, that thread/read says
// takes no direct input, that shares its directory with another top-level
// thread, or that does not have exactly one Codex window in its directory
// connected to this daemon ([CodexAttendance]): the daemon keeps a closed
// window's thread loaded and would run the turn headless. thread/resume (thread ID only, so it
// overrides nothing) then subscribes this connection and reads the settings:
// a policy other than "untrusted" or "on-request", a reviewer other than the
// user, a sandbox other than readOnly or workspaceWrite, or unreadable
// settings refuse the push as unprotected; a new thread with no rollout yet
// is unavailable instead. The dialer checks the socket peer is the current
// user (Linux) and caps message size. Only then does turn/start send the
// notice and the framed peer text as one text input; Codex steers an active
// turn instead of failing. The thread's own approval policy governs any
// action the turn takes. A thread without approvals is refused, unless the
// [UnprotectedPushPolicy] allow-lists the sender: the push then starts with
// a fixed untrusted-peer notice and answers
// [replydelivery.LiveOfferedUnprotected], so the journal marks it.
//
// The relay never answers a server request. Codex scopes approval requests
// to the thread and announces their resolution to every subscriber
// (serverRequest/resolved carries the thread ID), so the user's own client
// answers them; the relay closes its connection right after turn/start. If
// Codex ever routed approvals to the starting connection only, a closed
// connection would make the action fail rather than run unapproved.
type CodexAppServerNotifier struct {
	dialer     AppServerDialer
	target     CodexTarget
	socket     SocketResolver
	attendance CodexAttendance
	policy     UnprotectedPushPolicy
}

// NewCodexAppServerNotifier pushes to target through dialer after socket
// resolves the configured path to an owner-only socket, and only while
// attendance finds a Codex window in the thread's directory. It refuses
// every thread without approvals ([StrictAttendance]).
func NewCodexAppServerNotifier(dialer AppServerDialer, target CodexTarget, socket SocketResolver, attendance CodexAttendance) CodexAppServerNotifier {
	return NewCodexAppServerNotifierWithPolicy(dialer, target, socket, attendance, StrictAttendance{})
}

// NewCodexAppServerNotifierWithPolicy is [NewCodexAppServerNotifier] whose
// threads without approvals take pushes from the senders policy allows.
func NewCodexAppServerNotifierWithPolicy(dialer AppServerDialer, target CodexTarget, socket SocketResolver, attendance CodexAttendance, policy UnprotectedPushPolicy) CodexAppServerNotifier {
	return CodexAppServerNotifier{dialer: dialer, target: target, socket: socket, attendance: attendance, policy: policy}
}

// Offer connects, initializes, and starts (or steers) a turn on the thread.
// Failures before turn/start is written, and a turn/start the daemon
// rejected, are marked as not sent; any other failure may follow a started
// turn, so the core keeps the claim window instead of racing it.
func (notifier CodexAppServerNotifier) Offer(ctx context.Context, message replydelivery.LiveMessage) (replydelivery.LiveOffer, error) {
	if !notifier.target.Valid() {
		return replydelivery.LiveDeclined, fmt.Errorf("%w: Codex live-session target is incomplete", replydelivery.ErrLiveSessionUnavailable)
	}
	socket, err := notifier.socket.Resolve(notifier.target.SocketPath)
	if err != nil {
		return replydelivery.LiveDeclined, fmt.Errorf("%w: %w", replydelivery.ErrLiveSessionUnavailable, err)
	}
	ctx, cancel := context.WithTimeout(ctx, codexOfferTimeout)
	defer cancel()
	protection, err := notifier.push(ctx, socket, message)
	if err != nil {
		return replydelivery.LiveDeclined, err
	}
	return offerFor(protection), nil
}

// push runs the exchange on one connection and always closes it: the
// attended-thread checks, then turn/start.
func (notifier CodexAppServerNotifier) push(ctx context.Context, socket string, message replydelivery.LiveMessage) (codexProtection, error) {
	nonce, err := NewFrameNonce()
	if err != nil {
		return codexAttended, fmt.Errorf("%w: %w", replydelivery.ErrLiveOfferNotSent, err)
	}
	conn, protection, err := notifier.openAttendedThread(ctx, socket, message.Message.Sender)
	if err != nil {
		return protection, err
	}
	defer conn.Close()
	text := pushText(protection, message, nonce)
	return protection, startTurn(ctx, conn, codexTurnParams(notifier.target.Thread, message, text))
}

// openAttendedThread connects, initializes, and subscribes to the thread
// after confirming it is open and asks the user for approvals, or that the
// policy allow-lists sender for a thread without them. Nothing has been
// sent to the thread when it fails.
func (notifier CodexAppServerNotifier) openAttendedThread(ctx context.Context, socket string, sender replydelivery.PeerID) (AppServerConnection, codexProtection, error) {
	conn, err := notifier.dialer.Dial(ctx, socket)
	if err != nil {
		return nil, codexAttended, fmt.Errorf("%w: connect to the Codex app-server: %w", replydelivery.ErrLiveSessionUnavailable, err)
	}
	protection, err := codexAttended, initializeAppServer(ctx, conn)
	gate := codexThreadGate{thread: notifier.target.Thread, daemon: socket, attendance: notifier.attendance, unprotectedAllowed: notifier.policy.AllowsUnprotectedPush(sender)}
	if err == nil {
		protection, err = requireAttendedThread(ctx, conn, gate)
	}
	if err != nil {
		_ = conn.Close()
		return nil, protection, err
	}
	return conn, protection, nil
}

// initializeAppServer runs the initialize handshake.
func initializeAppServer(ctx context.Context, conn AppServerConnection) error {
	if err := conn.Call(ctx, "initialize", codexInitializeParams(), nil); err != nil {
		return fmt.Errorf("%w: initialize Codex app-server session: %w", replydelivery.ErrLiveOfferNotSent, err)
	}
	if err := conn.Notify(ctx, "initialized", nil); err != nil {
		return fmt.Errorf("%w: finish Codex app-server initialize: %w", replydelivery.ErrLiveOfferNotSent, err)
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
