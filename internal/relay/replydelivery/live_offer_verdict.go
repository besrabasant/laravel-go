// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import (
	"errors"
	"log/slog"
)

// liveVerdict is the result of considering one message for live delivery:
// either a fallback reason (not offered), or the journal outcome of an offer.
type liveVerdict struct {
	// fallback is why the message was not offered; empty when it was.
	fallback LiveFallbackReason
	// outcome is [OutcomeLiveOffered] or [OutcomeLiveOfferedUnprotected]
	// for an offer; unused otherwise.
	outcome Outcome
}

// notOffered is the verdict for a message that was not offered.
func notOffered(reason LiveFallbackReason) liveVerdict {
	return liveVerdict{fallback: reason}
}

// offered is the verdict for a message that was, or may have been, offered.
func offered(outcome Outcome) liveVerdict {
	return liveVerdict{outcome: outcome}
}

// offerVerdict maps the notifier's answer to a verdict. Only an error that
// proves nothing was sent lets the background turn run now; any other error
// may follow a delivered offer, so it keeps the claim window. Errors are
// logged by message ID only.
func offerVerdict(offer LiveOffer, err error, id MessageID) liveVerdict {
	switch {
	case errors.Is(err, ErrLiveSessionUnavailable):
		return notOffered(LiveFallbackUnavailable)
	case errors.Is(err, ErrLiveSessionUnprotected):
		return notOffered(LiveFallbackUnprotected)
	case errors.Is(err, ErrLiveOfferNotSent):
		slog.Warn("offer relay message to live session", "message_id", id, "error", err)
		return notOffered(LiveFallbackFailed)
	case err != nil:
		slog.Warn("live offer outcome unknown; treated as offered", "message_id", id, "error", err)
		return offered(OutcomeLiveOffered)
	}
	return offeredVerdict(offer)
}

// offeredVerdict maps a successful notifier answer.
func offeredVerdict(offer LiveOffer) liveVerdict {
	switch offer {
	case LiveOffered:
		return offered(OutcomeLiveOffered)
	case LiveOfferedUnprotected:
		return offered(OutcomeLiveOfferedUnprotected)
	case LiveNotifiedOnly:
		return notOffered(LiveFallbackNotifiedOnly)
	}
	return notOffered(LiveFallbackDeclined)
}
