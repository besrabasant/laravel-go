// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import "log/slog"

// reserveLiveOffer saves the claim window before the notifier runs, so a
// crash or restart during the offer finds the message offered: it is held
// until the deadline and never offered again. When the save fails it
// restores the record, reports false, and nothing is offered.
func (delivery *ReplyDelivery) reserveLiveOffer(message Message) bool {
	now := delivery.ports.Clock.Now()
	previous := delivery.schedule[message.ID]
	record := previous
	record.LiveClaimDeadline = now.Add(delivery.ports.Live.claimTimeout())
	record.ensureNextAttempt(now)
	delivery.schedule[message.ID] = record
	if err := delivery.ports.State.SaveSchedule(delivery.schedule); err != nil {
		slog.Warn("save live offer before offering; not offered", "message_id", message.ID, "error", err)
		delivery.schedule[message.ID] = previous
		return false
	}
	return true
}
