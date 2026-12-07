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
	launch    ClaudeLaunchCheck
	sessionID string
	path      ClaudeSocketPath
	socket    SocketCheck
}

// NewClaudeSessionRouter routes offers to the bridge of sessionID.
func NewClaudeSessionRouter(locator ClaudeSessionLocator, launch ClaudeLaunchCheck, sessionID string, path ClaudeSocketPath, socket SocketCheck) ClaudeSessionRouter {
	return ClaudeSessionRouter{locator: locator, launch: launch, sessionID: sessionID, path: path, socket: socket}
}

// Offer forwards to the registered session's bridge, declines when that
// session is not open on this host, and reports the channel unavailable
// when the session was started without development channels.
func (router ClaudeSessionRouter) Offer(ctx context.Context, message replydelivery.LiveMessage) (replydelivery.LiveOffer, error) {
	pid, err := router.locator.OwnerPID(router.sessionID)
	if err != nil {
		return replydelivery.LiveDeclined, fmt.Errorf("%w: find the registered Claude session: %w", replydelivery.ErrLiveOfferNotSent, err)
	}
	if pid <= 0 {
		return replydelivery.LiveDeclined, nil
	}
	if enabled, err := router.launch.DevelopmentChannelsEnabled(pid); err != nil || !enabled {
		return replydelivery.LiveDeclined, fmt.Errorf("%w: Claude session not started with %s", replydelivery.ErrLiveSessionUnavailable, developmentChannelsFlag)
	}
	return NewForwardingNotifier(router.path(pid), router.socket).Offer(ctx, message)
}
