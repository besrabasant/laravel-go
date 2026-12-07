// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"app/internal/relay/replydelivery"
)

// errInvalidDeliveryState rejects a state file with unusable entries rather
// than guessing, which could retry a parked message immediately.
var errInvalidDeliveryState = errors.New("autonomous relay state contains an invalid deadline")

// persistedDeliveryRecord is the on-disk form of one retry entry.
//
// Example file: {"41":{"next_attempt":"2026-12-06T19:01:00Z","unacknowledged_turns":2}}
//
// With live-session delivery a record also holds the claim deadline of an
// offered message, or why it was not offered:
// {"42":{"next_attempt":"0001-01-01T00:00:00Z","unacknowledged_turns":0,
// "live_claim_deadline":"2026-12-06T19:04:00Z"}}
//
// Files written before typed outcomes hold a bare deadline per message,
// {"41":"2026-12-06T19:01:00Z"}; those load with zero unacknowledged turns.
type persistedDeliveryRecord struct {
	NextAttempt         time.Time                        `json:"next_attempt"`
	UnacknowledgedTurns int                              `json:"unacknowledged_turns"`
	LiveClaimDeadline   time.Time                        `json:"live_claim_deadline,omitzero"`
	LiveFallback        replydelivery.LiveFallbackReason `json:"live_fallback,omitempty"`
}

// jsonDeliveryState is the [replydelivery.DeliveryState] adapter over the
// watcher's owner-only JSON state file.
type jsonDeliveryState struct {
	path string
}

// newJSONDeliveryState stores the schedule at path.
func newJSONDeliveryState(path string) jsonDeliveryState {
	return jsonDeliveryState{path: path}
}

// LoadSchedule restores retry state; a missing file is an empty schedule.
func (state jsonDeliveryState) LoadSchedule() (replydelivery.DeliverySchedule, error) {
	data, err := os.ReadFile(state.path)
	if os.IsNotExist(err) {
		return replydelivery.DeliverySchedule{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read autonomous relay state: %w", err)
	}
	return decodeDeliverySchedule(data)
}

// SaveSchedule atomically persists retry state with owner-only access.
func (state jsonDeliveryState) SaveSchedule(schedule replydelivery.DeliverySchedule) error {
	encoded := make(map[string]persistedDeliveryRecord, len(schedule))
	for id, record := range schedule {
		encoded[strconv.FormatInt(int64(id), 10)] = persistedDeliveryRecord(record)
	}
	data, err := json.Marshal(encoded)
	if err != nil {
		return fmt.Errorf("encode autonomous relay state: %w", err)
	}
	return writeOwnerOnlyFile(state.path, data)
}

// decodeDeliverySchedule validates every entry before use.
func decodeDeliverySchedule(data []byte) (replydelivery.DeliverySchedule, error) {
	var encoded map[string]json.RawMessage
	if err := json.Unmarshal(data, &encoded); err != nil {
		return nil, fmt.Errorf("decode autonomous relay state: %w", err)
	}
	schedule := make(replydelivery.DeliverySchedule, len(encoded))
	for rawID, rawRecord := range encoded {
		messageID, err := strconv.ParseInt(rawID, 10, 64)
		record, recordErr := decodeDeliveryRecord(rawRecord)
		if err != nil || recordErr != nil || messageID <= 0 {
			return nil, errInvalidDeliveryState
		}
		schedule[replydelivery.MessageID(messageID)] = record
	}
	return schedule, nil
}

// decodeDeliveryRecord accepts the current object form and the earlier bare deadline.
func decodeDeliveryRecord(raw json.RawMessage) (replydelivery.DeliveryRecord, error) {
	var record persistedDeliveryRecord
	if err := json.Unmarshal(raw, &record.NextAttempt); err != nil {
		if err := json.Unmarshal(raw, &record); err != nil {
			return replydelivery.DeliveryRecord{}, err
		}
	}
	if !record.valid() {
		return replydelivery.DeliveryRecord{}, errInvalidDeliveryState
	}
	return replydelivery.DeliveryRecord(record), nil
}

// valid requires a retry deadline, except for a message that so far only
// has a live-delivery decision, and a known live fallback reason.
func (record persistedDeliveryRecord) valid() bool {
	liveOnly := !record.LiveClaimDeadline.IsZero() || record.LiveFallback != replydelivery.LiveFallbackNone
	return (!record.NextAttempt.IsZero() || liveOnly) && record.UnacknowledgedTurns >= 0 && record.LiveFallback.Valid()
}
