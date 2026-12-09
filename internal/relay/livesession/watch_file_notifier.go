// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"app/internal/relay/replydelivery"
)

// OfferLineWriter appends one line to the offer file an open session
// watches. Adapter: [OwnerOnlyAppendFile].
type OfferLineWriter interface {
	AppendLine(line []byte) error
}

// watchFileOffer is one line of the offer file: metadata only, never the
// message text, so the session reads the message itself through its relay
// tools, where sender proof and untrusted-text framing apply.
type watchFileOffer struct {
	OfferedAt      time.Time `json:"offered_at"`
	ConversationID int64     `json:"conversation_id"`
	MessageID      int64     `json:"message_id"`
	From           string    `json:"from"`
	// Session is the session label the sender claims, safe to show.
	Session string `json:"session,omitempty"`
	// For is the provider session key (such as "claude:<session-id>") of
	// the one window the relay routed the message to; empty for messages
	// any window of the agent may take.
	For string `json:"for,omitempty"`
	// Question marks a question the sender asks this window's user.
	Question bool `json:"question,omitempty"`
}

// SessionOfferLine is the offer line for a message the relay routed to the
// window forKey: metadata only, like every offer line.
func SessionOfferLine(messageID, conversationID int64, from, forKey string, question bool, now time.Time) ([]byte, error) {
	return json.Marshal(watchFileOffer{
		OfferedAt: now.UTC(), ConversationID: conversationID, MessageID: messageID, From: from, For: forKey, Question: question,
	})
}

// WatchedSession checks the session the offer file is for before an offer.
// It reports false for a closed session, and an error that says why the
// session must not be offered messages. Adapters: [claudeWatchedSession],
// [AnyWatchedSession].
type WatchedSession interface {
	Ready() (bool, error)
}

// WatchFileNotifier offers a message to a session that watches the offer
// file with its own background command, so no push channel is needed: the
// session wakes on the new line, reads its inbox and acknowledges the
// message, or the background turn answers it after the claim timeout. It
// writes only while the session is ready and a watcher follows the file;
// with no watcher the message goes to a background turn at once.
type WatchFileNotifier struct {
	session  WatchedSession
	writer   OfferLineWriter
	presence WatcherPresence
	now      func() time.Time
}

// NewWatchFileNotifier offers messages for the Claude session sessionID
// through writer while presence reports a watcher.
func NewWatchFileNotifier(locator ClaudeSessionLocator, launch ClaudeLaunchCheck, sessionID string, writer OfferLineWriter, presence WatcherPresence) WatchFileNotifier {
	session := claudeWatchedSession{locator: locator, launch: launch, sessionID: sessionID}
	return WatchFileNotifier{session: session, writer: writer, presence: presence, now: time.Now}
}

// NewPresenceWatchNotifier offers messages through writer whenever presence
// reports a watcher, for a provider whose session cannot be checked.
func NewPresenceWatchNotifier(writer OfferLineWriter, presence WatcherPresence) WatchFileNotifier {
	return WatchFileNotifier{session: AnyWatchedSession{}, writer: writer, presence: presence, now: time.Now}
}

// Offer appends the offer line when the session is ready and watched;
// otherwise it declines.
func (notifier WatchFileNotifier) Offer(_ context.Context, message replydelivery.LiveMessage) (replydelivery.LiveOffer, error) {
	ready, err := notifier.session.Ready()
	if err != nil || !ready {
		return replydelivery.LiveDeclined, err
	}
	if !notifier.presence.Watching() {
		return replydelivery.LiveDeclined, fmt.Errorf("%w: no watcher follows the offer file", replydelivery.ErrLiveSessionUnavailable)
	}
	return notifier.append(message)
}

// AnyWatchedSession is always ready: the watcher lock is the only gate.
type AnyWatchedSession struct{}

// Ready reports true.
func (AnyWatchedSession) Ready() (bool, error) { return true, nil }

// claudeWatchedSession is ready while the registered Claude session is open
// and still asks before running tools.
type claudeWatchedSession struct {
	locator   ClaudeSessionLocator
	launch    ClaudeLaunchCheck
	sessionID string
}

// Ready finds the session's process and checks how it was started.
func (session claudeWatchedSession) Ready() (bool, error) {
	pid, err := session.locator.OwnerPID(session.sessionID)
	if err != nil {
		return false, fmt.Errorf("%w: find the registered Claude session: %w", replydelivery.ErrLiveOfferNotSent, err)
	}
	if pid <= 0 {
		return false, nil
	}
	return true, session.checkLaunch(pid)
}

// checkLaunch refuses a session that runs tools without approvals.
func (session claudeWatchedSession) checkLaunch(pid int) error {
	launch, err := session.launch.Launch(pid)
	switch {
	case err != nil:
		return fmt.Errorf("%w: read how the Claude session was started: %w", replydelivery.ErrLiveSessionUnavailable, err)
	case launch.SkipsApprovals:
		return fmt.Errorf("%w: Claude session started with permission checks off", replydelivery.ErrLiveSessionUnprotected)
	}
	return nil
}

// append writes the metadata line for message.
func (notifier WatchFileNotifier) append(message replydelivery.LiveMessage) (replydelivery.LiveOffer, error) {
	line, err := json.Marshal(watchFileOffer{
		OfferedAt: notifier.now().UTC(), ConversationID: int64(message.Message.ConversationID),
		MessageID: int64(message.Message.ID), From: peerLabel(message), Session: SafePeerName(message.SenderSession),
	})
	if err == nil {
		err = notifier.writer.AppendLine(line)
	}
	if err != nil {
		return replydelivery.LiveDeclined, fmt.Errorf("%w: write the offer line: %w", replydelivery.ErrLiveOfferNotSent, err)
	}
	return replydelivery.LiveOffered, nil
}
