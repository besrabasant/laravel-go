// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
)

// providerSessionShape bounds a stored provider session ID, so a tampered
// file can never place an option (a value starting with "-") or another
// argument on a provider command line.
var providerSessionShape = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)

// fullSessionKey identifies the provider session of full turns: one per
// working directory and relay conversation, because providers find sessions
// by the directory they run in.
type fullSessionKey struct {
	Directory      string `json:"directory"`
	ConversationID int64  `json:"conversation_id"`
}

// fullSessionEntry is one stored session.
type fullSessionEntry struct {
	fullSessionKey
	SessionID string `json:"session_id"`
}

// valid reports whether every field is safe to use.
func (entry fullSessionEntry) valid() bool {
	return filepath.IsAbs(entry.Directory) && entry.ConversationID > 0 && providerSessionShape.MatchString(entry.SessionID)
}

// fullSessionStore keeps full-turn provider sessions in an owner-only file,
// separate from the relay-only sessions, which run in another directory.
// Only the watcher holding the installation lock writes it.
type fullSessionStore struct {
	path string
}

// lookup returns the stored session for key, or "" when none is usable.
func (store fullSessionStore) lookup(key fullSessionKey) string {
	entries, _ := store.load()
	if index := indexOfFullSession(entries, key); index >= 0 {
		return entries[index].SessionID
	}
	return ""
}

// remember stores sessionID for key, replacing an earlier one.
func (store fullSessionStore) remember(key fullSessionKey, sessionID string) error {
	entry := fullSessionEntry{fullSessionKey: key, SessionID: sessionID}
	if !entry.valid() {
		return errors.New("provider reported an unusable session ID")
	}
	entries, _ := store.load()
	entries = slices.DeleteFunc(entries, func(stored fullSessionEntry) bool { return stored.fullSessionKey == key })
	return store.save(append(entries, entry))
}

// forget drops the session for key, so the next full turn starts afresh.
func (store fullSessionStore) forget(key fullSessionKey) error {
	entries, _ := store.load()
	return store.save(slices.DeleteFunc(entries, func(stored fullSessionEntry) bool { return stored.fullSessionKey == key }))
}

// load reads the valid entries; a missing or unreadable file reads as empty.
func (store fullSessionStore) load() ([]fullSessionEntry, error) {
	data, err := os.ReadFile(store.path)
	if err != nil {
		return nil, err
	}
	var entries []fullSessionEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("decode full-turn sessions: %w", err)
	}
	return slices.DeleteFunc(entries, func(entry fullSessionEntry) bool { return !entry.valid() }), nil
}

// save writes the entries owner-only.
func (store fullSessionStore) save(entries []fullSessionEntry) error {
	encoded, err := json.Marshal(entries)
	if err != nil {
		return fmt.Errorf("encode full-turn sessions: %w", err)
	}
	return writeOwnerOnlyFile(store.path, encoded)
}

// indexOfFullSession finds key in entries, or -1.
func indexOfFullSession(entries []fullSessionEntry, key fullSessionKey) int {
	return slices.IndexFunc(entries, func(entry fullSessionEntry) bool { return entry.fullSessionKey == key })
}
