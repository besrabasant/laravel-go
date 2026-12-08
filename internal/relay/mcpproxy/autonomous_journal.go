// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"time"

	"app/internal/relay"
	"app/internal/relay/replydelivery"
)

// turnJournalLimit is how many recent reply turns the journal keeps.
const turnJournalLimit = 50

// turnJournalEntry is the on-disk form of one reply attempt. It is limited to
// identifiers and outcome metadata by construction: message text, prompts,
// and provider output never reach the watcher's records, and must never be
// added here because they may hold decrypted content.
//
// Example entry:
//
//	{"started_at":"2026-12-07T10:00:00Z","finished_at":"2026-12-07T10:00:41Z","message_id":53,
//	 "conversation_id":5,"provider":"codex","outcome":"provider_failed",
//	 "failure_class":"provider_exit_status","acknowledged":false,"exit_code":1,
//	 "reply_mode":"fresh","fallback_reason":"fork_not_started"}
type turnJournalEntry struct {
	StartedAt      time.Time `json:"started_at"`
	FinishedAt     time.Time `json:"finished_at"`
	MessageID      int64     `json:"message_id"`
	ConversationID int64     `json:"conversation_id"`
	// SenderID is the sender's relay agent ID and From its pinned name when
	// that name is safe to show; From is empty otherwise.
	SenderID     int64                      `json:"sender_id,omitempty"`
	From         string                     `json:"from,omitempty"`
	Provider     relay.AgentClient          `json:"provider"`
	Outcome      replydelivery.Outcome      `json:"outcome"`
	FailureClass replydelivery.FailureClass `json:"failure_class,omitempty"`
	Acknowledged bool                       `json:"acknowledged"`
	ExitCode     *int                       `json:"exit_code,omitempty"`
	BridgeError  string                     `json:"bridge_error,omitempty"`
	// ReplyMode is forked or fresh; FallbackReason says why a fresh turn ran
	// while working-session replies are enabled. Neither carries session IDs
	// or paths.
	ReplyMode      replydelivery.ReplyMode      `json:"reply_mode,omitempty"`
	FallbackReason replydelivery.FallbackReason `json:"fallback_reason,omitempty"`
	// LiveFallbackReason says why a background turn ran although live
	// delivery is enabled; a pushed message is journaled with outcome
	// live_offered and reply_mode live.
	LiveFallbackReason replydelivery.LiveFallbackReason `json:"live_fallback_reason,omitempty"`
	// FullFallbackReason is why the turn ran relay-only although full
	// background turns are configured.
	FullFallbackReason replydelivery.FullFallbackReason `json:"full_fallback_reason,omitempty"`
}

// fileTurnJournal is the [replydelivery.TurnJournal] adapter: an owner-only
// JSON array of the last [turnJournalLimit] turns beside the watcher lock.
// Only the lock holder writes it.
type fileTurnJournal struct {
	path     string
	provider relay.AgentClient
	names    journalSenderNames
}

// newFileTurnJournal records turns for one installation's provider, naming
// senders through names.
func newFileTurnJournal(path string, provider relay.AgentClient, names journalSenderNames) fileTurnJournal {
	return fileTurnJournal{path: path, provider: provider, names: names}
}

// RecordTurn appends one entry and drops the oldest beyond the limit.
func (journal fileTurnJournal) RecordTurn(record replydelivery.TurnRecord) error {
	entries := append(journal.load(), journal.entry(record))
	if len(entries) > turnJournalLimit {
		entries = entries[len(entries)-turnJournalLimit:]
	}
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return fmt.Errorf("encode relay turn journal: %w", err)
	}
	return writeOwnerOnlyFile(journal.path, data)
}

// entry converts a core record to its stored form.
func (journal fileTurnJournal) entry(record replydelivery.TurnRecord) turnJournalEntry {
	return turnJournalEntry{
		StartedAt: record.StartedAt.UTC(), FinishedAt: record.FinishedAt.UTC(),
		MessageID: int64(record.MessageID), ConversationID: int64(record.ConversationID),
		SenderID: int64(record.Sender), From: journal.names.SenderName(record.Sender),
		Provider: journal.provider, Outcome: record.Outcome, FailureClass: record.FailureClass,
		Acknowledged: record.Acknowledged(), ExitCode: record.ExitCode, BridgeError: record.BridgeError,
		ReplyMode: record.ReplyMode, FallbackReason: record.Fallback, LiveFallbackReason: record.LiveFallback,
		FullFallbackReason: record.FullFallback,
	}
}

// load returns the stored entries with unknown wire values dropped. The
// journal is diagnostic only, so an unreadable file starts a fresh history
// instead of blocking delivery.
func (journal fileTurnJournal) load() []turnJournalEntry {
	data, err := os.ReadFile(journal.path)
	if err != nil {
		return nil
	}
	var entries []turnJournalEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		slog.Warn("relay turn journal unreadable; starting a new one", "error", err)
		return nil
	}
	return validTurnJournalEntries(entries)
}

// validTurnJournalEntries drops entries whose outcome, failure class, reply
// mode, or either fallback reason is not a known wire value, such as ones written by
// a newer watcher.
func validTurnJournalEntries(entries []turnJournalEntry) []turnJournalEntry {
	valid := entries[:0]
	for _, entry := range entries {
		if entry.Outcome.Valid() && entry.FailureClass.Valid() && entry.ReplyMode.Valid() && entry.FallbackReason.Valid() && entry.LiveFallbackReason.Valid() &&
			entry.FullFallbackReason.Valid() {
			valid = append(valid, entry)
		}
	}
	return valid
}
