// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import "time"

// RetryDelay is the wait after an attempt that failed before or during the
// turn (relay unreachable, provider failure, timeout). These failures say
// nothing about the message, so they are retried soon.
const RetryDelay = time.Minute

// ParkDuration is the wait once a message has been left unacknowledged by
// more turns than the backoff steps allow; it bounds model usage on a message
// the agent keeps declining.
const ParkDuration = 24 * time.Hour

// unacknowledgedBackoff is the wait after the 1st, 2nd, 3rd and 4th turn that
// finished without acknowledging. Later turns park for [ParkDuration].
var unacknowledgedBackoff = []time.Duration{
	time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour,
}

// DeliveryRecord is the retry state of one pending message.
type DeliveryRecord struct {
	// NextAttempt is the earliest time another turn may start.
	NextAttempt time.Time
	// UnacknowledgedTurns counts finished turns that left the message
	// pending; it selects the next backoff step.
	UnacknowledgedTurns int
	// LiveClaimDeadline is set once the message was offered to the user's
	// open session: no background turn runs before it. Zero when the
	// message was never offered.
	LiveClaimDeadline time.Time
	// LiveFallback is why the message was not offered live, recorded so
	// each message is considered for live delivery only once. Empty when it
	// was offered or live delivery is disabled.
	LiveFallback LiveFallbackReason
}

// liveDecided reports whether live delivery already handled this message,
// by offering it or by recording why it was not offered.
func (record DeliveryRecord) liveDecided() bool {
	return !record.LiveClaimDeadline.IsZero() || record.LiveFallback != LiveFallbackNone
}

// hadBackgroundTurn reports whether a background turn was reserved or ran
// for the message before live delivery considered it.
func (record DeliveryRecord) hadBackgroundTurn() bool {
	return record.UnacknowledgedTurns > 0 || !record.NextAttempt.IsZero()
}

// ensureNextAttempt gives a record that so far has only a live decision a
// retry deadline, because every persisted record must carry one.
func (record *DeliveryRecord) ensureNextAttempt(now time.Time) {
	if record.NextAttempt.IsZero() {
		record.NextAttempt = now
	}
}

// DeliverySchedule maps pending messages to their retry state. Messages
// without an entry are due immediately.
type DeliverySchedule map[MessageID]DeliveryRecord

// due reports whether a turn may start for the message now.
func (schedule DeliverySchedule) due(id MessageID, now time.Time) bool {
	record, scheduled := schedule[id]
	return !scheduled || now.After(record.NextAttempt)
}

// reserve sets a short deadline before a turn starts, so a crash mid-turn
// retries after [RetryDelay] instead of immediately.
func (schedule DeliverySchedule) reserve(id MessageID, now time.Time) {
	record := schedule[id]
	record.NextAttempt = now.Add(RetryDelay)
	schedule[id] = record
}

// recordOutcome applies the backoff policy for a finished attempt.
// Acknowledged messages leave the schedule; unacknowledged turns step through
// [unacknowledgedBackoff] then park; every other outcome retries soon.
func (schedule DeliverySchedule) recordOutcome(id MessageID, outcome Outcome, now time.Time) {
	record := schedule[id]
	switch outcome {
	case OutcomeAcknowledged:
		delete(schedule, id)
		return
	case OutcomeNotAcknowledged:
		record.UnacknowledgedTurns++
		record.NextAttempt = now.Add(unacknowledgedDelay(record.UnacknowledgedTurns))
	default:
		record.NextAttempt = now.Add(RetryDelay)
	}
	schedule[id] = record
}

// unacknowledgedDelay returns the backoff step for the n-th unacknowledged turn.
func unacknowledgedDelay(turns int) time.Duration {
	if turns < 1 || turns > len(unacknowledgedBackoff) {
		return ParkDuration
	}
	return unacknowledgedBackoff[turns-1]
}

// prune drops state for messages no longer pending, so the file stays small
// and an acknowledged message cannot be retried.
func (schedule DeliverySchedule) prune(pending []Message) {
	listed := make(map[MessageID]bool, len(pending))
	for _, message := range pending {
		listed[message.ID] = true
	}
	for id := range schedule {
		if !listed[id] {
			delete(schedule, id)
		}
	}
}
