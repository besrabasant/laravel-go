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
}

// WatchFileNotifier offers a message to a Claude session that watches the
// offer file with its own background monitor, so no development channel is
// needed: the session wakes on the new line, reads its inbox and
// acknowledges the message, or the background turn answers it after the
// claim timeout. It writes only while the registered session is open and a
// watcher follows the file, and never for a session started without tool
// approvals; with no watcher the message goes to a background turn at once.
type WatchFileNotifier struct {
	locator   ClaudeSessionLocator
	launch    ClaudeLaunchCheck
	sessionID string
	writer    OfferLineWriter
	presence  WatcherPresence
	now       func() time.Time
}

// NewWatchFileNotifier offers messages for sessionID through writer while
// presence reports a watcher.
func NewWatchFileNotifier(locator ClaudeSessionLocator, launch ClaudeLaunchCheck, sessionID string, writer OfferLineWriter, presence WatcherPresence) WatchFileNotifier {
	return WatchFileNotifier{locator: locator, launch: launch, sessionID: sessionID, writer: writer, presence: presence, now: time.Now}
}

// Offer appends the offer line when the registered session is open and
// still asks before running tools; otherwise it declines.
func (notifier WatchFileNotifier) Offer(_ context.Context, message replydelivery.LiveMessage) (replydelivery.LiveOffer, error) {
	pid, err := notifier.locator.OwnerPID(notifier.sessionID)
	if err != nil {
		return replydelivery.LiveDeclined, fmt.Errorf("%w: find the registered Claude session: %w", replydelivery.ErrLiveOfferNotSent, err)
	}
	if pid <= 0 {
		return replydelivery.LiveDeclined, nil
	}
	if err := notifier.checkLaunch(pid); err != nil {
		return replydelivery.LiveDeclined, err
	}
	if !notifier.presence.Watching() {
		return replydelivery.LiveDeclined, fmt.Errorf("%w: no watcher follows the offer file", replydelivery.ErrLiveSessionUnavailable)
	}
	return notifier.append(message)
}

// checkLaunch refuses a session that runs tools without approvals.
func (notifier WatchFileNotifier) checkLaunch(pid int) error {
	launch, err := notifier.launch.Launch(pid)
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
