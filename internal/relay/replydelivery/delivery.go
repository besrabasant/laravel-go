// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
)

// ReplyDelivery starts at most one background reply turn per due message and
// applies the retry policy to its outcome. It is not safe for concurrent use;
// the watcher's per-installation lock guarantees a single caller.
type ReplyDelivery struct {
	ports    ReplyDeliveryPorts
	schedule DeliverySchedule
	// forkBudget enforces [MaxForkedTurnsPerPeerPerHour].
	forkBudget *peerRateLimiter
	// liveBudget enforces [MaxLiveOffersPerPeerPerHour].
	liveBudget *peerRateLimiter
	// fullBudget enforces [MaxFullTurnsPerPeerPerHour].
	fullBudget *peerRateLimiter
}

// NewReplyDelivery restores the persisted retry schedule and returns a core
// ready to be driven by inbox events.
//
// Example:
//
//	delivery, err := replydelivery.NewReplyDelivery(ports)
//	if err != nil {
//		return err
//	}
//	err = delivery.DeliverPending(ctx) // after each wake or poll
func NewReplyDelivery(ports ReplyDeliveryPorts) (*ReplyDelivery, error) {
	schedule, err := ports.State.LoadSchedule()
	if err != nil {
		return nil, fmt.Errorf("load reply delivery schedule: %w", err)
	}
	if schedule == nil {
		schedule = DeliverySchedule{}
	}
	limits := ports.RateLimits.effective()
	return &ReplyDelivery{
		ports: ports, schedule: schedule,
		forkBudget: newPeerRateLimiter(limits.ForkedTurns), liveBudget: newPeerRateLimiter(limits.LiveOffers),
		fullBudget: newPeerRateLimiter(limits.FullTurns),
	}, nil
}

// DeliverPending reads the inbox once and runs a turn for each due, replyable
// message, in inbox order. It returns an error only when the inbox or the
// schedule cannot be used; failed turns are retried later per the policy.
func (delivery *ReplyDelivery) DeliverPending(ctx context.Context) error {
	pending, err := delivery.ports.Inbox.PendingMessages(ctx)
	if err != nil {
		return fmt.Errorf("list pending relay messages: %w", err)
	}
	for _, message := range pending {
		if ctx.Err() != nil {
			break
		}
		delivery.deliverIfDue(ctx, message)
	}
	delivery.schedule.prune(pending)
	return delivery.ports.State.SaveSchedule(delivery.schedule)
}

// deliverIfDue skips ineligible, live-held, or backed-off messages and logs
// failures by message ID only. Whether the message is due is read before
// live delivery records its decision. With live delivery enabled, a message
// is offered to the open session first, and the inbox is re-read right
// before any background turn so an acknowledgement from that session wins.
func (delivery *ReplyDelivery) deliverIfDue(ctx context.Context, message Message) {
	if !message.eligibleForTurn() || message.ForSession {
		return
	}
	due := delivery.schedule.due(message.ID, delivery.ports.Clock.Now())
	live := delivery.decideLive(ctx, message)
	if live.hold || !due {
		return
	}
	if err := delivery.deliver(ctx, message, live.fallback); err != nil {
		slog.Warn("deliver relay reply turn", "message_id", message.ID, "error", err)
	}
}

// deliver takes the conversation's turn lock, reserves a retry slot, runs
// one attempt, then records its outcome and leaves a session note. A held
// lock skips the attempt before the reservation, so the message stays due.
// The reservation is saved first so a crash during the turn cannot cause an
// immediate retry.
func (delivery *ReplyDelivery) deliver(ctx context.Context, message Message, live LiveFallbackReason) error {
	lease, acquired := delivery.lockConversation(message)
	if !acquired {
		return nil
	}
	defer releaseConversation(lease, message)
	delivery.schedule.reserve(message.ID, delivery.ports.Clock.Now())
	if err := delivery.ports.State.SaveSchedule(delivery.schedule); err != nil {
		return err
	}
	record := delivery.attempt(ctx, message)
	record.LiveFallback = live
	delivery.schedule.recordOutcome(message.ID, record.Outcome, delivery.ports.Clock.Now())
	journalErr := delivery.ports.Journal.RecordTurn(record)
	delivery.leaveNote(ctx, message, record)
	return errors.Join(journalErr, delivery.ports.State.SaveSchedule(delivery.schedule))
}

// attempt checks reachability, then runs and classifies the turn. An
// unreachable relay ends the attempt before any model turn is spent, and a
// provider thread open elsewhere ends it before the relay is even checked.
func (delivery *ReplyDelivery) attempt(ctx context.Context, message Message) TurnRecord {
	record := TurnRecord{StartedAt: delivery.ports.Clock.Now(), MessageID: message.ID, ConversationID: message.ConversationID, Sender: message.Sender}
	if delivery.sessionBusy(ctx, message, &record) {
		record.FinishedAt = record.StartedAt
		return record
	}
	if err := delivery.ports.Reachability.CheckReachable(ctx); err != nil {
		record.Outcome, record.FailureClass, record.BridgeError = OutcomeBridgeUnavailable, FailureBridgeStart, err.Error()
	} else {
		delivery.runTurn(ctx, message, &record)
	}
	record.FinishedAt = delivery.ports.Clock.Now()
	return record
}

// runTurn launches the provider, full, forked or fresh, and always verifies
// acknowledgement afterwards, because a provider may acknowledge and still
// exit with an error, time out, or omit its session ID.
func (delivery *ReplyDelivery) runTurn(ctx context.Context, message Message, record *TurnRecord) {
	if delivery.answeredMeanwhile(ctx, message, record) {
		return
	}
	launch := classifyLaunch(delivery.launch(ctx, message, record))
	acknowledged, verifyErr := delivery.acknowledged(ctx, message)
	record.Outcome, record.FailureClass = launch.settle(acknowledged, verifyErr)
	record.ExitCode = launch.exitCode
}

// acknowledged reports whether the message has left the inbox. An unreadable
// inbox is an error, never an acknowledgement.
func (delivery *ReplyDelivery) acknowledged(ctx context.Context, message Message) (bool, error) {
	pending, err := delivery.ports.Inbox.PendingMessages(ctx)
	if err != nil {
		slog.Warn("verify relay reply acknowledgement", "message_id", message.ID, "error", err)
		return false, err
	}
	return !message.pendingIn(pending), nil
}
