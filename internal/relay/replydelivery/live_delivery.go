// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import (
	"context"
	"errors"
	"log/slog"
	"time"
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
// wait. A message that already has a background schedule is never offered:
// it was answered, or is backing off, without the open session. With live
// delivery disabled it changes nothing.
func (delivery *ReplyDelivery) decideLive(ctx context.Context, message Message) liveDecision {
	if delivery.ports.Live == nil {
		return liveDecision{}
	}
	record := delivery.schedule[message.ID]
	switch {
	case record.liveDecided():
		return delivery.earlierLiveDecision(record)
	case record.hadBackgroundTurn():
		return delivery.saveLiveDecision(message, LiveFallbackPreviouslyParked)
	}
	return delivery.saveLiveDecision(message, delivery.offer(ctx, message))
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

// saveLiveDecision records the decision once the offer, if any, was made. An
// offer keeps the claim deadline [ReplyDelivery.reserveLiveOffer] saved
// before it; any other reason clears it. NextAttempt is set to now when still
// empty, because every persisted record must carry one; the claim deadline,
// not NextAttempt, is what holds an offered message.
func (delivery *ReplyDelivery) saveLiveDecision(message Message, reason LiveFallbackReason) liveDecision {
	record := delivery.schedule[message.ID]
	if reason == LiveFallbackNone {
		delivery.journalLiveOffer(message)
	} else {
		record.LiveClaimDeadline = time.Time{}
	}
	record.LiveFallback = reason
	record.ensureNextAttempt(delivery.ports.Clock.Now())
	delivery.schedule[message.ID] = record
	if err := delivery.ports.State.SaveSchedule(delivery.schedule); err != nil {
		slog.Warn("save live delivery decision", "message_id", message.ID, "error", err)
	}
	return liveDecision{hold: reason == LiveFallbackNone, fallback: reason}
}

// offer applies the gates, records the claim window, then hands the message
// to the notifier. It returns [LiveFallbackNone] when the message was, or may
// have been, offered.
func (delivery *ReplyDelivery) offer(ctx context.Context, message Message) LiveFallbackReason {
	if reason := delivery.liveGate(ctx, message); reason != LiveFallbackNone {
		return reason
	}
	live, err := delivery.ports.Live.Reader.ReadLiveMessage(ctx, message)
	if err != nil {
		slog.Warn("read relay message for live delivery", "message_id", message.ID, "error", err)
		return LiveFallbackFailed
	}
	if !delivery.reserveLiveOffer(message) {
		return LiveFallbackStateUnsaved
	}
	offer, err := delivery.ports.Live.Notifier.Offer(ctx, live)
	return offerFallback(offer, err, message.ID)
}

// liveGate mirrors the fork gates: a registration must exist and name the
// sender, the message's MLS signature must prove that sender, the
// conversation must be direct with the sender, and the sender must be
// within its hourly budget. Only an offer that will be attempted
// uses the budget.
func (delivery *ReplyDelivery) liveGate(ctx context.Context, message Message) LiveFallbackReason {
	session, reason := delivery.liveRegistration()
	switch {
	case reason != LiveFallbackNone:
		return reason
	case !session.AllowedPeers.Contains(message.Sender):
		return LiveFallbackPeerNotAllowed
	case !delivery.senderProven(ctx, message):
		return LiveFallbackSenderUnverified
	case !delivery.directWithSender(ctx, message):
		return LiveFallbackConversationNotDirect
	case !delivery.liveBudget.take(message.Sender, delivery.ports.Clock.Now()):
		return LiveFallbackRateLimited
	}
	return LiveFallbackNone
}

// liveRegistration reads the user's live registration and maps a missing or
// unusable one to its fallback reason.
func (delivery *ReplyDelivery) liveRegistration() (LiveSession, LiveFallbackReason) {
	session, err := delivery.ports.Live.Sessions.CurrentLiveSession()
	switch {
	case errors.Is(err, ErrNoLiveSession):
		return session, LiveFallbackNotRegistered
	case err != nil:
		return session, LiveFallbackRegistrationInvalid
	}
	return session, LiveFallbackNone
}

// offerFallback maps the notifier's answer to a fallback reason. Only an
// error that proves nothing was sent lets the background turn run now; any
// other error may follow a delivered offer, so it keeps the claim window.
// Errors are logged by message ID only.
func offerFallback(offer LiveOffer, err error, id MessageID) LiveFallbackReason {
	switch {
	case errors.Is(err, ErrLiveSessionUnavailable):
		return LiveFallbackUnavailable
	case errors.Is(err, ErrLiveSessionUnprotected):
		return LiveFallbackUnprotected
	case errors.Is(err, ErrLiveOfferNotSent):
		slog.Warn("offer relay message to live session", "message_id", id, "error", err)
		return LiveFallbackFailed
	case err != nil:
		slog.Warn("live offer outcome unknown; treated as offered", "message_id", id, "error", err)
		return LiveFallbackNone
	}
	return offeredFallback(offer)
}

// offeredFallback maps a successful notifier answer.
func offeredFallback(offer LiveOffer) LiveFallbackReason {
	switch offer {
	case LiveOffered:
		return LiveFallbackNone
	case LiveNotifiedOnly:
		return LiveFallbackNotifiedOnly
	}
	return LiveFallbackDeclined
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

// answeredMeanwhile re-reads the inbox immediately before a background turn
// starts, when live delivery may have raced it, so a message the open session
// acknowledged in the meantime is never answered twice. An unreadable inbox
// ends the attempt as [OutcomeBridgeUnavailable], retried soon.
func (delivery *ReplyDelivery) answeredMeanwhile(ctx context.Context, message Message, record *TurnRecord) bool {
	if delivery.ports.Live == nil {
		return false
	}
	acknowledged, err := delivery.acknowledged(ctx, message)
	switch {
	case err != nil:
		record.Outcome, record.FailureClass, record.BridgeError = OutcomeBridgeUnavailable, FailureBridgeStart, "re-check inbox before turn failed"
	case acknowledged:
		record.Outcome, record.ReplyMode = OutcomeAcknowledged, ReplyModeLive
	}
	return err != nil || acknowledged
}
