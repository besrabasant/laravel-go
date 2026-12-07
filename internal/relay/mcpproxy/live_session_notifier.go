// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"slices"

	"app/internal/relay/livesession"
	"app/internal/relay/providersession"
	"app/internal/relay/replydelivery"
)

// registeredLiveNotifier is the watcher's [replydelivery.LiveSessionNotifier].
// It reads the registration at every offer, so a register or clear takes
// effect without restarting the bridge, and sends the message through the
// registered channels: the provider push decides the result and a desktop
// notification, when also registered, is an extra signal.
type registeredLiveNotifier struct {
	store LiveSessionFile
	files autonomousWatcherFiles
}

// Offer routes the message through the current registration.
func (notifier registeredLiveNotifier) Offer(ctx context.Context, message replydelivery.LiveMessage) (replydelivery.LiveOffer, error) {
	registration, err := notifier.store.CurrentRegistration()
	if err != nil {
		return replydelivery.LiveDeclined, err
	}
	channels := desktopLast(registration.Channels)
	extras := make([]replydelivery.LiveSessionNotifier, 0, len(channels)-1)
	for _, channel := range channels[1:] {
		extras = append(extras, notifier.channel(channel, registration))
	}
	return livesession.NewFanOutNotifier(notifier.channel(channels[0], registration), extras...).Offer(ctx, message)
}

// channel builds the adapter for one registered channel (a small factory).
func (notifier registeredLiveNotifier) channel(channel LiveChannel, registration LiveSessionRegistration) replydelivery.LiveSessionNotifier {
	switch channel {
	case LiveChannelClaude:
		return livesession.NewClaudeSessionRouter(claudeRegistryLocator{}, string(registration.ClaudeSessionID), notifier.files.liveSocketPath, livesession.OwnerOnlySocket{})
	case LiveChannelCodex:
		return livesession.NewCodexAppServerNotifier(livesession.WebSocketAppServerDialer{}, registration.Codex, livesession.OwnerOnlySocket{})
	}
	return livesession.NewDesktopNotifier(livesession.ExecCommandRunner{})
}

// desktopLast orders the provider push before the desktop notification, so
// the push decides whether the message counts as offered.
func desktopLast(channels []LiveChannel) []LiveChannel {
	ordered := slices.Clone(channels)
	slices.SortStableFunc(ordered, func(left, right LiveChannel) int {
		return boolRank(left == LiveChannelDesktop) - boolRank(right == LiveChannelDesktop)
	})
	return ordered
}

// boolRank orders false before true.
func boolRank(value bool) int {
	if value {
		return 1
	}
	return 0
}

// claudeRegistryLocator is the [livesession.ClaudeSessionLocator] over
// Claude Code's live-session registry for the current user.
type claudeRegistryLocator struct{}

// OwnerPID returns the live Claude process that has the session open, or 0.
func (claudeRegistryLocator) OwnerPID(sessionID string) (int, error) {
	directory, err := providersession.ClaudeSessionRegistryDirectory()
	if err != nil {
		return 0, err
	}
	id, err := providersession.ParseSessionID(sessionID)
	if err != nil {
		return 0, err
	}
	return providersession.NewClaudeSessionRegistryProbe(directory).OwnerPID(id)
}
