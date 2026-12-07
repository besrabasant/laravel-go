// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"context"
	"fmt"

	"app/internal/relay/replydelivery"
)

// ClaudeSessionLocator finds the process that has a Claude Code session open.
// Adapter: providersession.ClaudeSessionRegistryProbe, which reads Claude
// Code's own live-session registry and verifies the process still runs.
type ClaudeSessionLocator interface {
	OwnerPID(sessionID string) (int, error)
}

// ClaudeSocketPath returns the listener socket of the bridge whose parent
// (its stdio client) is the Claude process with the given PID.
type ClaudeSocketPath func(claudePID int) string

// ClaudeSessionRouter delivers to the registered Claude session only: it
// looks up the process that has that session open and forwards to the
// listener of that process's bridge. When the session is not open, or its
// bridge was not started with live delivery, the offer is declined; it is
// never pushed into some other session.
type ClaudeSessionRouter struct {
	locator   ClaudeSessionLocator
	sessionID string
	path      ClaudeSocketPath
	socket    SocketCheck
}

// NewClaudeSessionRouter routes offers to the bridge of sessionID.
func NewClaudeSessionRouter(locator ClaudeSessionLocator, sessionID string, path ClaudeSocketPath, socket SocketCheck) ClaudeSessionRouter {
	return ClaudeSessionRouter{locator: locator, sessionID: sessionID, path: path, socket: socket}
}

// Offer forwards to the registered session's bridge, or declines when that
// session is not open on this host.
func (router ClaudeSessionRouter) Offer(ctx context.Context, message replydelivery.LiveMessage) (replydelivery.LiveOffer, error) {
	pid, err := router.locator.OwnerPID(router.sessionID)
	if err != nil {
		return replydelivery.LiveDeclined, fmt.Errorf("find the registered Claude session: %w", err)
	}
	if pid <= 0 {
		return replydelivery.LiveDeclined, nil
	}
	return NewForwardingNotifier(router.path(pid), router.socket).Offer(ctx, message)
}
