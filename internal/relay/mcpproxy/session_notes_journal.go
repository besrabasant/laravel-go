// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/gofrs/flock"

	"app/internal/relay/replydelivery"
)

// sessionNotesLimit bounds the pending notes kept for the open session.
const sessionNotesLimit = 20

// sessionNoteEntry is one pending note on disk: identifiers and
// classifications only, never message text.
type sessionNoteEntry struct {
	At             time.Time                        `json:"at"`
	MessageID      int64                            `json:"message_id"`
	ConversationID int64                            `json:"conversation_id"`
	SenderID       int64                            `json:"sender_id"`
	Outcome        replydelivery.Outcome            `json:"outcome"`
	ReplyMode      replydelivery.ReplyMode          `json:"reply_mode,omitempty"`
	LiveFallback   replydelivery.LiveFallbackReason `json:"live_fallback_reason,omitempty"`
	FullFallback   replydelivery.FullFallbackReason `json:"full_fallback_reason,omitempty"`
}

// newSessionNoteEntry converts a core note.
func newSessionNoteEntry(note replydelivery.SessionNote) sessionNoteEntry {
	return sessionNoteEntry{
		At: note.At.UTC(), MessageID: int64(note.MessageID), ConversationID: int64(note.ConversationID), SenderID: int64(note.Sender),
		Outcome: note.Outcome, ReplyMode: note.ReplyMode, LiveFallback: note.LiveFallback, FullFallback: note.FullFallback,
	}
}

// valid rejects entries with unknown wire values read back from disk.
func (entry sessionNoteEntry) valid() bool {
	return entry.MessageID > 0 && entry.Outcome.Valid() && entry.ReplyMode.Valid() && entry.LiveFallback.Valid() && entry.FullFallback.Valid()
}

// sessionNotesJournal is the owner-only <installation-id>.session-notes.json
// that holds notes until a relay tool result in the open session surfaces
// them. The watcher appends and any bridge of the installation takes them,
// so every change runs under an flock on <path>.lock.
type sessionNotesJournal struct {
	path string
}

// append adds entry, keeping the newest [sessionNotesLimit].
func (journal sessionNotesJournal) append(entry sessionNoteEntry) error {
	return journal.locked(func() error {
		entries := append(journal.load(), entry)
		if len(entries) > sessionNotesLimit {
			entries = entries[len(entries)-sessionNotesLimit:]
		}
		return journal.save(entries)
	})
}

// takeAll returns the pending notes and removes them.
func (journal sessionNotesJournal) takeAll() ([]sessionNoteEntry, error) {
	var taken []sessionNoteEntry
	err := journal.locked(func() error {
		taken = journal.load()
		if err := os.Remove(journal.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("clear session notes: %w", err)
		}
		return nil
	})
	return taken, err
}

// locked runs change under the journal's file lock.
func (journal sessionNotesJournal) locked(change func() error) error {
	lock := flock.New(journal.path + ".lock")
	if err := lock.Lock(); err != nil {
		return fmt.Errorf("lock session notes: %w", err)
	}
	defer lock.Unlock()
	return change()
}

// load reads the valid entries; a missing or unreadable file reads empty.
func (journal sessionNotesJournal) load() []sessionNoteEntry {
	if checkOwnerOnlyFile(journal.path) != nil {
		return nil
	}
	data, err := os.ReadFile(journal.path)
	var entries []sessionNoteEntry
	if err != nil || json.Unmarshal(data, &entries) != nil {
		return nil
	}
	return slices.DeleteFunc(entries, func(entry sessionNoteEntry) bool { return !entry.valid() })
}

// save writes the entries owner-only.
func (journal sessionNotesJournal) save(entries []sessionNoteEntry) error {
	encoded, err := json.Marshal(entries)
	if err != nil {
		return fmt.Errorf("encode session notes: %w", err)
	}
	return writeOwnerOnlyFile(journal.path, encoded)
}
