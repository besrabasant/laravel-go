// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"context"

	"app/internal/relay/replydelivery"
)

// NoLiveSession declines every offer, which is the behaviour without live
// delivery: the core runs the background turn at once (live_declined).
type NoLiveSession struct{}

// Offer declines.
func (NoLiveSession) Offer(context.Context, replydelivery.LiveMessage) (replydelivery.LiveOffer, error) {
	return replydelivery.LiveDeclined, nil
}
