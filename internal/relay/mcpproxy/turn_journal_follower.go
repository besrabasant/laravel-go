// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"time"

	"app/internal/relay/replydelivery"
)

// turnKey identifies one journal entry.
type turnKey struct {
	messageID int64
	startedAt time.Time
}

// TurnJournalFollower reports background turns journaled after it started,
// so a watching session learns about exchanges that happened without it.
// Live offers and attempts that ran no turn are skipped. The journal is
// rewritten whole, so entries are told apart by message and start time.
type TurnJournalFollower struct {
	path string
	seen map[turnKey]bool
}

// NewTurnJournalFollower follows the journal of installationID, ignoring
// every entry already in it.
func NewTurnJournalFollower(installationID string) (*TurnJournalFollower, error) {
	files, err := prepareAutonomousWatcherFiles(installationID)
	if err != nil {
		return nil, err
	}
	follower := &TurnJournalFollower{path: files.journalPath, seen: map[turnKey]bool{}}
	follower.Poll()
	return follower, nil
}

// Poll returns the background turns journaled since the last poll.
func (follower *TurnJournalFollower) Poll() []DeliveryRecord {
	var fresh []DeliveryRecord
	for _, entry := range recentDeliveries(follower.path, turnJournalLimit) {
		key := turnKey{messageID: entry.MessageID, startedAt: entry.StartedAt}
		if !follower.seen[key] && isBackgroundTurn(entry) {
			fresh = append(fresh, entry)
		}
		follower.seen[key] = true
	}
	return fresh
}

// isBackgroundTurn reports whether a model turn ran outside the session.
func isBackgroundTurn(entry DeliveryRecord) bool {
	return entry.ReplyMode != "" && entry.ReplyMode != replydelivery.ReplyModeLive
}
