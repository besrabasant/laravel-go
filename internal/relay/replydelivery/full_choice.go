// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import (
	"context"
	"errors"
)

// fullChoice is the core's full-turn decision for one attempt: run the turn
// as the full agent in directory, or record why it stays relay-only.
type fullChoice struct {
	run       bool
	directory AgentWorkingDirectory
	fallback  FullFallbackReason
}

// relayOnlyChoice keeps the turn relay-only for the given reason.
func relayOnlyChoice(reason FullFallbackReason) fullChoice {
	return fullChoice{fallback: reason}
}

// chooseFull runs a full turn only when full mode is on, a launcher exists,
// the sender is a full-turn peer proven by the message's MLS signature, the
// conversation is direct with that sender, and the sender is within its
// hourly budget. Full mode off, or no policy port, is not a fallback.
func (delivery *ReplyDelivery) chooseFull(ctx context.Context, message Message) fullChoice {
	policy, reason := delivery.backgroundPolicy()
	switch {
	case reason != FullFallbackNone:
		return relayOnlyChoice(reason)
	case policy.Mode != BackgroundModeFull:
		return relayOnlyChoice(FullFallbackNone)
	case delivery.ports.FullLauncher == nil:
		return relayOnlyChoice(FullFallbackUnsupported)
	}
	return delivery.fullChoiceForSender(ctx, policy, message)
}

// fullChoiceForSender applies the per-peer gates in the same order as forks
// and live pushes. Only a full turn that will run uses the budget.
func (delivery *ReplyDelivery) fullChoiceForSender(ctx context.Context, policy BackgroundPolicy, message Message) fullChoice {
	switch {
	case !policy.FullPeers.Contains(message.Sender):
		return relayOnlyChoice(FullFallbackPeerNotAllowed)
	case !delivery.senderProven(ctx, message):
		return relayOnlyChoice(FullFallbackSenderUnverified)
	case !delivery.directWithSender(ctx, message):
		return relayOnlyChoice(FullFallbackConversationNotDirect)
	case !delivery.fullBudget.take(message.Sender, delivery.ports.Clock.Now()):
		return relayOnlyChoice(FullFallbackRateLimited)
	}
	return fullChoice{run: true, directory: policy.Directory}
}

// backgroundPolicy reads the current policy and maps a failed read to its
// fallback reason. Without the port every turn is relay-only.
func (delivery *ReplyDelivery) backgroundPolicy() (BackgroundPolicy, FullFallbackReason) {
	if delivery.ports.Background == nil {
		return DefaultBackgroundPolicy(), FullFallbackNone
	}
	policy, err := delivery.ports.Background.CurrentBackgroundPolicy()
	switch {
	case errors.Is(err, ErrBackgroundDirectoryMissing):
		return policy, FullFallbackDirectoryMissing
	case err != nil:
		return policy, FullFallbackPolicyInvalid
	}
	return policy, FullFallbackNone
}

// fullModeConfigured reports whether the user configured full turns, read
// fresh, so the inbox is re-checked before such a turn even without live
// delivery.
func (delivery *ReplyDelivery) fullModeConfigured() bool {
	policy, reason := delivery.backgroundPolicy()
	return reason == FullFallbackNone && policy.Mode == BackgroundModeFull
}

// launch runs a full turn when the policy allows it and otherwise the
// relay-only turn (forked or fresh). A full turn that never started falls
// back to the relay-only turn in the same attempt, because the peer has not
// been answered; one that started keeps its own result.
func (delivery *ReplyDelivery) launch(ctx context.Context, message Message, record *TurnRecord) error {
	choice := delivery.chooseFull(ctx, message)
	record.FullFallback = choice.fallback
	if choice.run {
		err := delivery.ports.FullLauncher.LaunchFullTurn(ctx, FullTurn{Message: message, Directory: choice.directory})
		if !errors.Is(err, ErrFullTurnNotStarted) || ctx.Err() != nil {
			record.ReplyMode = ReplyModeFull
			return err
		}
		record.FullFallback = FullFallbackNotStarted
	}
	return delivery.launchRelayOnly(ctx, message, record)
}
