// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import (
	"context"
	"errors"
)

// turnChoice is the core's decision for one attempt: fork the working
// session, or run a fresh turn and say why.
type turnChoice struct {
	mode     ReplyMode
	fallback FallbackReason
	session  WorkingSession // Set only for [ReplyModeForked].
}

// freshTurnChoice selects a fresh turn for the given reason.
func freshTurnChoice(reason FallbackReason) turnChoice {
	return turnChoice{mode: ReplyModeFresh, fallback: reason}
}

// chooseTurn forks the registered working session when the feature is
// enabled, the provider can fork, a usable registration exists, the sender
// is one of its allowed peers and proven by the message's MLS signature, the conversation is direct with that sender,
// and the sender is within its hourly fork budget. A fresh turn without a fallback reason is the configured mode, not
// a fallback.
func (delivery *ReplyDelivery) chooseTurn(ctx context.Context, message Message) turnChoice {
	switch {
	case delivery.ports.WorkingSessions == nil:
		return freshTurnChoice(FallbackNone)
	case delivery.ports.Forker == nil:
		return freshTurnChoice(FallbackForkUnsupported)
	}
	session, err := delivery.ports.WorkingSessions.CurrentWorkingSession()
	if err != nil {
		return freshTurnChoice(fallbackForLookup(err))
	}
	return delivery.choiceForSender(ctx, session, message)
}

// choiceForSender applies the per-peer opt-in, the MLS proof of the sender,
// the direct-conversation check, then the rate limit. Only a fork that will actually run uses the
// sender's budget.
func (delivery *ReplyDelivery) choiceForSender(ctx context.Context, session WorkingSession, message Message) turnChoice {
	if !session.AllowedPeers.Contains(message.Sender) {
		return freshTurnChoice(FallbackPeerNotAllowed)
	}
	if !delivery.senderProven(ctx, message) {
		return freshTurnChoice(FallbackSenderUnverified)
	}
	if !delivery.directWithSender(ctx, message) {
		return freshTurnChoice(FallbackConversationNotDirect)
	}
	if !delivery.forkBudget.take(message.Sender, delivery.ports.Clock.Now()) {
		return freshTurnChoice(FallbackRateLimited)
	}
	return turnChoice{mode: ReplyModeForked, session: session}
}

// directWithSender fails closed: a missing port or a roster error counts as
// not direct, so a fork never answers into a group it cannot confirm.
func (delivery *ReplyDelivery) directWithSender(ctx context.Context, message Message) bool {
	if delivery.ports.Membership == nil {
		return false
	}
	direct, err := delivery.ports.Membership.IsDirectWith(ctx, message.ConversationID, message.Sender)
	return err == nil && direct
}

// fallbackForLookup maps a [WorkingSessions] error to its journaled reason.
func fallbackForLookup(err error) FallbackReason {
	switch {
	case errors.Is(err, ErrNoWorkingSession):
		return FallbackNoRegistration
	case errors.Is(err, ErrWorkingDirectoryMissing):
		return FallbackDirectoryMissing
	}
	return FallbackRegistrationInvalid
}

// launchRelayOnly runs the chosen relay-only turn and records its mode. A
// fork that never started falls back to a fresh turn in the same attempt,
// because the peer has not been answered; a fork that started keeps its own
// result and is retried by the normal policy.
func (delivery *ReplyDelivery) launchRelayOnly(ctx context.Context, message Message, record *TurnRecord) error {
	choice := delivery.chooseTurn(ctx, message)
	if choice.mode == ReplyModeForked {
		err := delivery.ports.Forker.ForkTurn(ctx, ForkedTurn{Message: message, Session: choice.session})
		if !errors.Is(err, ErrForkNotStarted) || ctx.Err() != nil {
			record.ReplyMode = ReplyModeForked
			return err
		}
		choice = freshTurnChoice(FallbackForkNotStarted)
	}
	record.ReplyMode, record.Fallback = choice.mode, choice.fallback
	return delivery.ports.Launcher.LaunchTurn(ctx, FreshTurn{Message: message, Fallback: choice.fallback})
}
