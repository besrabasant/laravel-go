// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"context"
	"log/slog"

	"app/internal/relay/replydelivery"
)

// FanOutNotifier offers through a primary notifier, whose answer is the
// result, and also signals through best-effort extras such as a desktop
// notification. An extra's failure is logged and never changes the result.
type FanOutNotifier struct {
	primary replydelivery.LiveSessionNotifier
	extras  []replydelivery.LiveSessionNotifier
}

// NewFanOutNotifier combines primary with extras.
//
// Example:
//
//	notifier := livesession.NewFanOutNotifier(claude, livesession.NewDesktopNotifier(livesession.ExecCommandRunner{}))
func NewFanOutNotifier(primary replydelivery.LiveSessionNotifier, extras ...replydelivery.LiveSessionNotifier) FanOutNotifier {
	return FanOutNotifier{primary: primary, extras: extras}
}

// Offer runs the primary first, then each extra.
func (notifier FanOutNotifier) Offer(ctx context.Context, message replydelivery.LiveMessage) (replydelivery.LiveOffer, error) {
	offer, err := notifier.primary.Offer(ctx, message)
	for _, extra := range notifier.extras {
		if _, extraErr := extra.Offer(ctx, message); extraErr != nil {
			slog.Warn("extra live-session signal", "message_id", message.Message.ID, "error", extraErr)
		}
	}
	return offer, err
}
