// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"log/slog"
	"slices"

	"app/internal/relay/livesession"
	"app/internal/relay/providersession"
	"app/internal/relay/replydelivery"
)

// registeredLiveNotifier is the watcher's [replydelivery.LiveSessionNotifier].
// It reads the registration at every offer, so a register or clear takes
// effect without restarting the bridge, and sends the message through the
// registered channels: the provider push decides the result and a desktop
// notification, when also registered, is an extra signal. A desktop-only
// registration notifies the user and answers [replydelivery.LiveNotifiedOnly],
// because nothing can claim the message, so the background turn runs now.
type registeredLiveNotifier struct {
	store LiveSessionFile
	files autonomousWatcherFiles
	// unprotected decides which senders may push into a Codex thread that
	// runs without approvals; the user's delivery settings, read per offer.
	unprotected livesession.UnprotectedPushPolicy
}

// Offer routes the message through the current registration.
func (notifier registeredLiveNotifier) Offer(ctx context.Context, message replydelivery.LiveMessage) (replydelivery.LiveOffer, error) {
	registration, err := notifier.store.CurrentRegistration()
	if err != nil {
		return replydelivery.LiveDeclined, err
	}
	channels := desktopLast(registration.Channels)
	if channels[0] == LiveChannelDesktop {
		return notifyOnly(ctx, notifier.channel(LiveChannelDesktop, registration), message)
	}
	extras := make([]replydelivery.LiveSessionNotifier, 0, len(channels)-1)
	for _, channel := range channels[1:] {
		extras = append(extras, notifier.channel(channel, registration))
	}
	return livesession.NewFanOutNotifier(notifier.channel(channels[0], registration), extras...).Offer(ctx, message)
}

// notifyOnly shows the desktop notification and reports that nothing will
// claim the message; a failed notification is logged by message ID only.
func notifyOnly(ctx context.Context, desktop replydelivery.LiveSessionNotifier, message replydelivery.LiveMessage) (replydelivery.LiveOffer, error) {
	if _, err := desktop.Offer(ctx, message); err != nil {
		slog.Warn("desktop live-session notification", "message_id", message.Message.ID, "error", err)
	}
	return replydelivery.LiveNotifiedOnly, nil
}

// channel builds the adapter for one registered channel (a small factory).
func (notifier registeredLiveNotifier) channel(channel LiveChannel, registration LiveSessionRegistration) replydelivery.LiveSessionNotifier {
	switch channel {
	case LiveChannelClaude:
		return livesession.NewClaudeSessionRouter(claudeRegistryLocator{}, livesession.ProcClaudeLaunchCheck{}, string(registration.ClaudeSessionID), notifier.files.liveSocketPath, livesession.OwnerOnlySocket{})
	case LiveChannelWatch:
		return notifier.watchFile(registration)
	case LiveChannelCodex:
		return livesession.NewCodexAppServerNotifierWithPolicy(livesession.WebSocketAppServerDialer{}, registration.Codex,
			livesession.LinkedOwnerOnlySocket{}, livesession.NewProcCodexAttendance(), notifier.unprotected)
	}
	return livesession.NewDesktopNotifier(livesession.ExecCommandRunner{})
}

// liveOffersMaxBytes bounds the offer file; past it the file starts over.
const liveOffersMaxBytes = 64 << 10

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

// watchFile builds the offer-file notifier: checked against the registered
// Claude session, or gated by the watcher lock alone for a provider with no
// session to check (Antigravity).
func (notifier registeredLiveNotifier) watchFile(registration LiveSessionRegistration) replydelivery.LiveSessionNotifier {
	writer := livesession.NewOwnerOnlyAppendFile(notifier.files.liveOffersPath, liveOffersMaxBytes)
	presence := livesession.NewFileLockPresence(notifier.files.liveWatchLockPath)
	if registration.ClaudeSessionID == "" {
		return livesession.NewPresenceWatchNotifier(writer, presence)
	}
	return livesession.NewWatchFileNotifier(claudeRegistryLocator{}, livesession.ProcClaudeLaunchCheck{}, string(registration.ClaudeSessionID), writer, presence)
}
