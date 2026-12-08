// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"log/slog"

	"app/internal/relay/livesession"
	"app/internal/relay/replydelivery"
)

// sessionNoteSignal is one place besides the journal where a note is shown.
type sessionNoteSignal interface {
	SendNote(ctx context.Context, text string) error
}

// sessionNoteDispatcher is the [replydelivery.SessionNotes] adapter. It
// always journals the note, for the next relay tool result in the open
// session, and shows it as a desktop notice; it also writes it into the
// registered session itself: a Claude channel note, or a Codex
// thread/inject_items note. Signals are best-effort and logged by message
// ID only.
type sessionNoteDispatcher struct {
	journal      sessionNotesJournal
	desktop      sessionNoteSignal
	registration LiveSessionFile
	files        autonomousWatcherFiles
}

// newSessionNoteDispatcher notes for the bridge's installation.
func newSessionNoteDispatcher(bridge autonomousBridge, files autonomousWatcherFiles) sessionNoteDispatcher {
	return sessionNoteDispatcher{
		journal: sessionNotesJournal{path: files.sessionNotesPath}, desktop: livesession.NewDesktopNoteNotifier(livesession.ExecCommandRunner{}),
		registration: LiveSessionFile{path: files.liveSessionPath, provider: bridge.client}, files: files,
	}
}

// AddNote journals the note, then signals it.
func (dispatcher sessionNoteDispatcher) AddNote(ctx context.Context, note replydelivery.SessionNote) error {
	entry := newSessionNoteEntry(note)
	err := dispatcher.journal.append(entry)
	for _, signal := range dispatcher.signals() {
		if signalErr := signal.SendNote(ctx, entry.text()); signalErr != nil {
			slog.Warn("show relay session note", "message_id", note.MessageID, "error", signalErr)
		}
	}
	return err
}

// signals returns the desktop notice plus the registered session's channel.
func (dispatcher sessionNoteDispatcher) signals() []sessionNoteSignal {
	signals := []sessionNoteSignal{dispatcher.desktop}
	registration, err := dispatcher.registration.CurrentRegistration()
	if err != nil {
		return signals
	}
	for _, channel := range registration.Channels {
		if signal, ok := dispatcher.channelSignal(channel, registration); ok {
			signals = append(signals, signal)
		}
	}
	return signals
}

// channelSignal builds the session-side signal of one channel (factory).
func (dispatcher sessionNoteDispatcher) channelSignal(channel LiveChannel, registration LiveSessionRegistration) (sessionNoteSignal, bool) {
	switch channel {
	case LiveChannelClaude:
		return livesession.NewClaudeSessionRouter(claudeRegistryLocator{}, livesession.ProcClaudeLaunchCheck{}, string(registration.ClaudeSessionID), dispatcher.files.liveSocketPath, livesession.OwnerOnlySocket{}), true
	case LiveChannelCodex:
		return livesession.NewCodexThreadNoter(livesession.WebSocketAppServerDialer{}, registration.Codex, livesession.LinkedOwnerOnlySocket{}), true
	}
	return nil, false
}
