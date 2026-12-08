// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import (
	"context"
	"log/slog"
	"time"
)

// SessionNote tells the user's open session that a background turn handled
// a message it was offered or considered for. It carries identifiers and
// classifications only, never the message text, so it can be shown in the
// session, a desktop notice, and a local journal.
type SessionNote struct {
	At             time.Time
	MessageID      MessageID
	ConversationID ConversationID
	// Sender is the relay agent the message came from; adapters label it.
	Sender       PeerID
	Outcome      Outcome
	ReplyMode    ReplyMode
	LiveFallback LiveFallbackReason
	FullFallback FullFallbackReason
}

// SessionNotes leaves a [SessionNote] where the user's open session will see
// it. Delivery is best-effort: an error is logged and never changes the
// attempt's outcome. Adapters: the owner-only notes journal surfaced in the
// next relay tool result, a desktop notice, and the session's own channel.
type SessionNotes interface {
	AddNote(ctx context.Context, note SessionNote) error
}

// noteWorthy reports whether a finished attempt should leave a note: live
// delivery considered the message, and a background model turn actually ran
// for it. Busy sessions, an unreachable relay, and messages the open session
// acknowledged meanwhile leave none.
func noteWorthy(record TurnRecord) bool {
	switch {
	case record.LiveFallback == LiveFallbackNone, record.ReplyMode == ReplyModeLive:
		return false
	case record.Outcome == OutcomeSessionBusy, record.Outcome == OutcomeBridgeUnavailable:
		return false
	}
	return true
}

// leaveNote adds the note for a noteworthy attempt when notes are enabled.
func (delivery *ReplyDelivery) leaveNote(ctx context.Context, message Message, record TurnRecord) {
	if delivery.ports.Notes == nil || !noteWorthy(record) {
		return
	}
	note := SessionNote{
		At: record.FinishedAt, MessageID: message.ID, ConversationID: message.ConversationID, Sender: message.Sender,
		Outcome: record.Outcome, ReplyMode: record.ReplyMode, LiveFallback: record.LiveFallback, FullFallback: record.FullFallback,
	}
	if err := delivery.ports.Notes.AddNote(ctx, note); err != nil {
		slog.Warn("leave relay session note", "message_id", message.ID, "error", err)
	}
}
