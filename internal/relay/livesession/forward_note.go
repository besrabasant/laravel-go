// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"context"
	"errors"
	"fmt"

	"app/internal/relay/replydelivery"
)

// forwardKind tells the listener what a forwarded frame carries. The
// values travel between processes of one user, so they are stable strings.
type forwardKind string

const (
	// forwardKindOffer (empty, for compatibility) carries a relay message.
	forwardKindOffer forwardKind = ""
	// forwardKindNote carries a relay-generated session note.
	forwardKindNote forwardKind = "note"
)

// maxNoteLength bounds a forwarded note; relay notes are one short line.
const maxNoteLength = 2000

// LiveChannelSink is what a session's bridge serves to the watcher: offers
// of relay messages and informational notes. [ClaudeChannelNotifier] is it.
type LiveChannelSink interface {
	replydelivery.LiveSessionNotifier
	// WriteNote writes an informational note to the session.
	WriteNote(ctx context.Context, text string) error
}

// validFrame accepts an offer with positive identifiers or a bounded note.
func (offer forwardedOffer) validFrame() bool {
	switch offer.Kind {
	case forwardKindOffer:
		return offer.valid()
	case forwardKindNote:
		return offer.Note != "" && len(offer.Note) <= maxNoteLength
	}
	return false
}

// noteStatus maps a note write to the listener's answer.
func noteStatus(err error) forwardStatus {
	if err != nil {
		return forwardNotSent
	}
	return forwardOffered
}

// SendNote forwards a note to the listener, with the same owner and token
// checks as an offer. Any answer other than written is an error.
func (notifier ForwardingNotifier) SendNote(ctx context.Context, text string) error {
	if err := notifier.socket.OwnerOnly(notifier.socketPath); err != nil {
		return err
	}
	token, err := readForwardToken(ForwardTokenPath(notifier.socketPath))
	if err != nil {
		return fmt.Errorf("read live-session token: %w", err)
	}
	answer, err := notifier.exchange(ctx, forwardedOffer{Token: string(token), Kind: forwardKindNote, Note: text})
	if err == nil && answer.Status != forwardOffered {
		err = errors.New("the session's bridge did not write the note: " + string(answer.Status))
	}
	return err
}
