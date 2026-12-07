// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import (
	"context"
	"errors"
	"log/slog"
)

// liveDecision is what live-session delivery decided for one message.
type liveDecision struct {
	// hold is true while an offered message is inside its claim window:
	// no background turn may start for it yet.
	hold bool
	// fallback is why a background turn runs although live delivery is
	// enabled; [LiveFallbackNone] when it is disabled.
	fallback LiveFallbackReason
}

// decideLive offers a message to the user's open session at most once and
// then reports, on every later pass, whether the background turn must still
// wait. With live delivery disabled it changes nothing.
func (delivery *ReplyDelivery) decideLive(ctx context.Context, message Message) liveDecision {
	if delivery.ports.Live == nil {
		return liveDecision{}
	}
	if record := delivery.schedule[message.ID]; record.liveDecided() {
		return delivery.earlierLiveDecision(record)
	}
	return delivery.offerLive(ctx, message)
}

// earlierLiveDecision holds an offered message until its claim deadline and
// then falls back with [LiveFallbackUnclaimed]; a message that was not
// offered keeps the reason recorded when it was considered.
func (delivery *ReplyDelivery) earlierLiveDecision(record DeliveryRecord) liveDecision {
	if record.LiveClaimDeadline.IsZero() {
		return liveDecision{fallback: record.LiveFallback}
	}
	if delivery.ports.Clock.Now().Before(record.LiveClaimDeadline) {
		return liveDecision{hold: true}
	}
	return liveDecision{fallback: LiveFallbackUnclaimed}
}

// offerLive runs the gates and the offer, then persists the decision before
// anything else happens, so a restart never offers the same message twice.
func (delivery *ReplyDelivery) offerLive(ctx context.Context, message Message) liveDecision {
	reason := delivery.offer(ctx, message)
	record := delivery.schedule[message.ID]
	if reason == LiveFallbackNone {
		record.LiveClaimDeadline = delivery.ports.Clock.Now().Add(delivery.ports.Live.claimTimeout())
		delivery.journalLiveOffer(message)
	}
	record.LiveFallback = reason
	delivery.schedule[message.ID] = record
	if err := delivery.ports.State.SaveSchedule(delivery.schedule); err != nil {
		slog.Warn("save live delivery decision", "message_id", message.ID, "error", err)
	}
	return liveDecision{hold: reason == LiveFallbackNone, fallback: reason}
}

// offer applies the registration, peer, direct-conversation, and rate-limit
// gates, then hands the message to the notifier. It returns
// [LiveFallbackNone] only when the message was offered.
func (delivery *ReplyDelivery) offer(ctx context.Context, message Message) LiveFallbackReason {
	if reason := delivery.liveGate(ctx, message); reason != LiveFallbackNone {
		return reason
	}
	live, err := delivery.ports.Live.Reader.ReadLiveMessage(ctx, message)
	if err != nil {
		slog.Warn("read relay message for live delivery", "message_id", message.ID, "error", err)
		return LiveFallbackFailed
	}
	offer, err := delivery.ports.Live.Notifier.Offer(ctx, live)
	return offerFallback(offer, err, message.ID)
}

// liveGate mirrors the fork gates: a registration must exist, name the
// sender, the conversation must be direct with the sender, and the sender
// must be within its hourly budget. Only an offer that will be attempted
// uses the budget.
func (delivery *ReplyDelivery) liveGate(ctx context.Context, message Message) LiveFallbackReason {
	session, err := delivery.ports.Live.Sessions.CurrentLiveSession()
	switch {
	case errors.Is(err, ErrNoLiveSession):
		return LiveFallbackNotRegistered
	case err != nil:
		return LiveFallbackRegistrationInvalid
	case !session.AllowedPeers.Contains(message.Sender):
		return LiveFallbackPeerNotAllowed
	case !delivery.directWithSender(ctx, message):
		return LiveFallbackConversationNotDirect
	case !delivery.liveBudget.take(message.Sender, delivery.ports.Clock.Now()):
		return LiveFallbackRateLimited
	}
	return LiveFallbackNone
}

// offerFallback maps the notifier's answer to a fallback reason; an error is
// logged by message ID only and counts as a failed offer.
func offerFallback(offer LiveOffer, err error, id MessageID) LiveFallbackReason {
	if err != nil {
		slog.Warn("offer relay message to live session", "message_id", id, "error", err)
		return LiveFallbackFailed
	}
	if offer != LiveOffered {
		return LiveFallbackDeclined
	}
	return LiveFallbackNone
}

// journalLiveOffer records the offer itself, metadata only, so the journal
// shows why no background turn ran right away.
func (delivery *ReplyDelivery) journalLiveOffer(message Message) {
	now := delivery.ports.Clock.Now()
	record := TurnRecord{StartedAt: now, FinishedAt: now, MessageID: message.ID, ConversationID: message.ConversationID, Outcome: OutcomeLiveOffered, ReplyMode: ReplyModeLive}
	if err := delivery.ports.Journal.RecordTurn(record); err != nil {
		slog.Warn("journal live offer", "message_id", message.ID, "error", err)
	}
}

// stillPending re-reads the inbox right before a background turn that live
// delivery may have raced, so a message the open session acknowledged in the
// meantime is never answered twice. An unreadable inbox counts as "not
// pending" for this pass: the turn waits for the next pass instead.
func (delivery *ReplyDelivery) stillPending(ctx context.Context, message Message) bool {
	pending, err := delivery.ports.Inbox.PendingMessages(ctx)
	if err != nil {
		slog.Warn("re-check relay message before background turn", "message_id", message.ID, "error", err)
		return false
	}
	return message.pendingIn(pending)
}
