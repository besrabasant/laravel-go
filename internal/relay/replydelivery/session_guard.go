// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import (
	"context"
	"log/slog"
)

// sessionBusy asks the [ProviderSessionGuard] whether the message's provider
// thread is open elsewhere and, if so, records [OutcomeSessionBusy]. The
// schedule then retries after [RetryDelay] without counting an
// unacknowledged turn, because no model saw the message. The check runs
// before the relay reachability probe, which would otherwise publish a
// KeyPackage on every retry while the user keeps the thread open.
//
// A failed check is logged and treated as not busy: an unreadable marker
// must not stall delivery forever, and the provider still guards its own
// transcript.
func (delivery *ReplyDelivery) sessionBusy(ctx context.Context, message Message, record *TurnRecord) bool {
	open, err := delivery.ports.Sessions.SessionOpenElsewhere(ctx, message)
	if err != nil {
		slog.Warn("check provider session before reply turn", "message_id", message.ID, "error", err)
		return false
	}
	if open {
		record.Outcome, record.FailureClass = OutcomeSessionBusy, FailureSessionOpenElsewhere
	}
	return open
}
