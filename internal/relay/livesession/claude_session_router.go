// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"context"
	"fmt"
	"log/slog"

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
// session is not open on this host, reports the channel unavailable when the
// session was started without development channels, and refuses a session
// started without tool approvals.
func (router ClaudeSessionRouter) Offer(ctx context.Context, message replydelivery.LiveMessage) (replydelivery.LiveOffer, error) {
	pid, err := router.locator.OwnerPID(router.sessionID)
	if err != nil {
		return replydelivery.LiveDeclined, fmt.Errorf("%w: find the registered Claude session: %w", replydelivery.ErrLiveOfferNotSent, err)
	}
	if pid <= 0 {
		return replydelivery.LiveDeclined, nil
	}
	if err := router.checkLaunch(pid); err != nil {
		return replydelivery.LiveDeclined, err
	}
	return router.forward(ctx, router.path(pid), message)
}

// forward hands the offer to the bridge's socket, or reports the channel
// unavailable, with one log line, when that path is too long to dial.
func (router ClaudeSessionRouter) forward(ctx context.Context, path string, message replydelivery.LiveMessage) (replydelivery.LiveOffer, error) {
	if err := CheckSocketPath(path); err != nil {
		slog.Warn("live-session socket path too long; set XDG_RUNTIME_DIR or a shorter cache directory", "error", err)
		return replydelivery.LiveDeclined, fmt.Errorf("%w: %w", replydelivery.ErrLiveSessionUnavailable, err)
	}
	return NewForwardingNotifier(path, router.socket).Offer(ctx, message)
}

// checkLaunch accepts only a session that reads channel notifications and
// still asks the user before running tools.
func (router ClaudeSessionRouter) checkLaunch(pid int) error {
	launch, err := router.launch.Launch(pid)
	switch {
	case err != nil || !launch.DevelopmentChannels:
		return fmt.Errorf("%w: Claude session not started with %s", replydelivery.ErrLiveSessionUnavailable, developmentChannelsFlag)
	case launch.SkipsApprovals:
		return fmt.Errorf("%w: Claude session started with permission checks off", replydelivery.ErrLiveSessionUnprotected)
	}
	return nil
}
