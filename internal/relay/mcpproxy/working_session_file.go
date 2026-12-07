// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"app/internal/relay"
	"app/internal/relay/replydelivery"
)

// workingSessionRecord is the on-disk registration: the provider, session
// ID, symlink-resolved directory, allowed peers, and registration time.
//
// Example:
//
//	{"provider":"claude","session_id":"3f1c2a4e-1111-4222-8333-944455556666",
//	 "directory":"/home/me/project","peers":[12],"registered_at":"2026-12-07T10:00:00Z"}
type workingSessionRecord struct {
	Provider     relay.AgentClient           `json:"provider"`
	SessionID    string                      `json:"session_id"`
	Directory    string                      `json:"directory"`
	Peers        replydelivery.PeerAllowlist `json:"peers"`
	RegisteredAt time.Time                   `json:"registered_at"`
}

// WorkingSessionFile stores one installation's working-session registration
// in an owner-only file beside the watcher lock. It is the
// [replydelivery.WorkingSessionRegistration] behind the user's
// relay:agent:working-session commands and the [replydelivery.WorkingSessions]
// the watcher reads before each reply; the last registration wins.
type WorkingSessionFile struct {
	path     string
	provider relay.AgentClient
}

// OpenWorkingSessionFile returns the registration file of an installation
// and creates its owner-only watcher directory.
//
// Example:
//
//	store, err := mcpproxy.OpenWorkingSessionFile(installationID, relay.ClientClaude)
func OpenWorkingSessionFile(installationID string, provider relay.AgentClient) (WorkingSessionFile, error) {
	files, err := prepareAutonomousWatcherFiles(installationID)
	return newWorkingSessionFile(files.workingSessionPath, provider), err
}

// newWorkingSessionFile stores registrations for one provider at path.
func newWorkingSessionFile(path string, provider relay.AgentClient) WorkingSessionFile {
	return WorkingSessionFile{path: path, provider: provider}
}

// RegisterWorkingSession resolves the directory's symlinks, checks the peer
// list, and atomically replaces the registration. The session ID is already
// a parsed UUID.
func (store WorkingSessionFile) RegisterWorkingSession(session replydelivery.WorkingSession) error {
	directory, err := resolveWorkingDirectory(session.Directory)
	if err != nil {
		return err
	}
	if !session.AllowedPeers.Valid() {
		return errors.New("name at least one peer whose messages may be answered from the working session")
	}
	record := workingSessionRecord{Provider: store.provider, SessionID: string(session.ID), Directory: directory, Peers: session.AllowedPeers, RegisteredAt: session.RegisteredAt.UTC()}
	encoded, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("encode working session: %w", err)
	}
	return writeOwnerOnlyFile(store.path, encoded)
}

// ClearWorkingSession removes the registration; clearing an absent one is
// not an error.
func (store WorkingSessionFile) ClearWorkingSession() error {
	if err := os.Remove(store.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("clear working session: %w", err)
	}
	return nil
}

// CurrentWorkingSession reads and re-validates the registration, so a
// tampered file can never place an option or a relative path on a provider
// command line, and a directory swapped for a symlink is not used.
func (store WorkingSessionFile) CurrentWorkingSession() (replydelivery.WorkingSession, error) {
	data, err := os.ReadFile(store.path)
	if errors.Is(err, os.ErrNotExist) {
		return replydelivery.WorkingSession{}, replydelivery.ErrNoWorkingSession
	}
	if err != nil {
		return replydelivery.WorkingSession{}, fmt.Errorf("read working session: %w", err)
	}
	return store.decode(data)
}

// decode validates every stored field before the session is used.
func (store WorkingSessionFile) decode(data []byte) (replydelivery.WorkingSession, error) {
	var record workingSessionRecord
	if err := json.Unmarshal(data, &record); err != nil {
		return replydelivery.WorkingSession{}, fmt.Errorf("decode working session: %w", err)
	}
	if record.Provider != store.provider || !record.Peers.Valid() {
		return replydelivery.WorkingSession{}, errors.New("working session registration is for another provider or names no valid peer")
	}
	id, err := replydelivery.ParseWorkingSessionID(record.SessionID)
	if err != nil {
		return replydelivery.WorkingSession{}, err
	}
	err = verifyResolvedWorkingDirectory(record.Directory)
	return replydelivery.WorkingSession{ID: id, Directory: record.Directory, AllowedPeers: record.Peers, RegisteredAt: record.RegisteredAt}, err
}
