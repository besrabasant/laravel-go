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

	"app/internal/relay"
	"app/internal/relay/livesession"
	"app/internal/relay/replydelivery"
)

// LiveSessionRegistration is the user's choice of the open session that
// receives live pushes: the provider target, the peers allowed to push, and
// the channels to use. Only the relay:agent:live-session commands create
// one, or a bridge from its own command-line peers; no MCP tool can.
type LiveSessionRegistration struct {
	// ClaudeSessionID is the registered Claude Code session (Claude only).
	ClaudeSessionID replydelivery.WorkingSessionID
	// Codex is the registered thread and daemon socket (Codex only).
	Codex livesession.CodexTarget
	// AllowedPeers are the only senders whose messages are pushed.
	AllowedPeers replydelivery.PeerAllowlist
	// Channels are the delivery channels, provider push first.
	Channels []LiveChannel
	// RegisteredAt is when the session was registered.
	RegisteredAt time.Time
	// Source is who registered it; a record without one is manual.
	Source LiveRegistrationSource
	// ID names a self-registration's bridge start (self-registrations only).
	ID LiveRegistrationID
	// Withdrawn marks a self-registration its bridge set aside while no
	// window has the session open; it receives no pushes until restored.
	Withdrawn bool
}

// liveSessionRecord is the on-disk registration.
//
// Example:
//
//	{"provider":"codex","codex_thread_id":"019a...","codex_socket":"/home/me/.codex/app-server-control/app-server-control.sock",
//	 "peers":[12],"channels":["codex-app-server","desktop"],"registered_at":"2026-12-07T10:00:00Z",
//	 "source":"self","registration_id":"9c1f..."}
type liveSessionRecord struct {
	Provider        relay.AgentClient           `json:"provider"`
	ClaudeSessionID string                      `json:"claude_session_id,omitempty"`
	CodexThreadID   string                      `json:"codex_thread_id,omitempty"`
	CodexSocket     string                      `json:"codex_socket,omitempty"`
	Peers           replydelivery.PeerAllowlist `json:"peers"`
	Channels        []LiveChannel               `json:"channels"`
	RegisteredAt    time.Time                   `json:"registered_at"`
	Source          LiveRegistrationSource      `json:"source,omitempty"`
	RegistrationID  LiveRegistrationID          `json:"registration_id,omitempty"`
	Active          *bool                       `json:"active,omitempty"`
}

// LiveSessionFile stores one installation's live-session registration in an
// owner-only file beside the watcher lock. It is the
// [replydelivery.LiveSessions] adapter the watcher reads before each offer.
type LiveSessionFile struct {
	path     string
	provider relay.AgentClient
}

// OpenLiveSessionFile returns the registration file of an installation and
// creates its owner-only watcher directory.
func OpenLiveSessionFile(installationID string, provider relay.AgentClient) (LiveSessionFile, error) {
	files, err := prepareAutonomousWatcherFiles(installationID)
	return LiveSessionFile{path: files.liveSessionPath, provider: provider}, err
}

// RegisterLiveSession stores a manual registration from the register
// command, replacing any earlier one under the registration lock.
func (store LiveSessionFile) RegisterLiveSession(registration LiveSessionRegistration) error {
	registration.Source, registration.ID = LiveRegistrationManual, ""
	return store.withRegistrationLock(func() error { return store.write(registration) })
}

// write validates the registration for this provider and atomically
// replaces the file. No channels selects the provider's own push (desktop
// for Antigravity). A Codex socket must already be an owner-only socket of
// the current user, so register while Codex runs.
func (store LiveSessionFile) write(registration LiveSessionRegistration) error {
	if len(registration.Channels) == 0 {
		registration.Channels = defaultLiveChannels(store.provider)
	}
	if err := store.validate(registration); err != nil {
		return err
	}
	if err := checkCodexSocketWhenActive(registration); err != nil {
		return err
	}
	encoded, err := json.Marshal(store.record(registration))
	if err != nil {
		return fmt.Errorf("encode live session: %w", err)
	}
	return writeOwnerOnlyFile(store.path, encoded)
}

// ClearLiveSession removes any registration under the registration lock;
// clearing an absent one is not an error.
func (store LiveSessionFile) ClearLiveSession() error {
	return store.withRegistrationLock(store.removeRegistration)
}

// removeRegistration deletes the file; the caller holds the lock.
func (store LiveSessionFile) removeRegistration() error {
	if err := os.Remove(store.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("clear live session: %w", err)
	}
	return nil
}

// CurrentRegistration reads and re-validates the registration on every
// call, after confirming the file is still an owner-only regular file of
// the current user, so a tampered or replaced file can never redirect a push.
// A withdrawn self-registration reads as none.
func (store LiveSessionFile) CurrentRegistration() (LiveSessionRegistration, error) {
	registration, err := store.storedRegistration()
	if err == nil && registration.Withdrawn {
		return LiveSessionRegistration{}, replydelivery.ErrNoLiveSession
	}
	return registration, err
}

// storedRegistration reads and validates the record, withdrawn or not.
func (store LiveSessionFile) storedRegistration() (LiveSessionRegistration, error) {
	err := checkOwnerOnlyFile(store.path)
	if errors.Is(err, os.ErrNotExist) {
		return LiveSessionRegistration{}, replydelivery.ErrNoLiveSession
	}
	if err != nil {
		return LiveSessionRegistration{}, fmt.Errorf("live session file: %w", err)
	}
	data, err := os.ReadFile(store.path)
	if err != nil {
		return LiveSessionRegistration{}, fmt.Errorf("read live session: %w", err)
	}
	return store.decode(data)
}

// CurrentLiveSession is the core's view of the registration.
func (store LiveSessionFile) CurrentLiveSession() (replydelivery.LiveSession, error) {
	registration, err := store.CurrentRegistration()
	return replydelivery.LiveSession{AllowedPeers: registration.AllowedPeers, RegisteredAt: registration.RegisteredAt}, err
}

// decode parses the stored record and validates every field.
func (store LiveSessionFile) decode(data []byte) (LiveSessionRegistration, error) {
	var record liveSessionRecord
	if err := json.Unmarshal(data, &record); err != nil {
		return LiveSessionRegistration{}, fmt.Errorf("decode live session: %w", err)
	}
	if record.Provider != store.provider {
		return LiveSessionRegistration{}, errors.New("live session registration is for another provider")
	}
	registration := record.registration()
	return registration, store.validate(registration)
}

// registration converts the stored form; a record without a source is a
// manual one, as every registration was before self-registration.
func (record liveSessionRecord) registration() LiveSessionRegistration {
	registration := LiveSessionRegistration{
		ClaudeSessionID: replydelivery.WorkingSessionID(record.ClaudeSessionID),
		Codex:           livesession.CodexTarget{Thread: livesession.CodexThreadID(record.CodexThreadID), SocketPath: record.CodexSocket},
		AllowedPeers:    record.Peers, Channels: record.Channels, RegisteredAt: record.RegisteredAt,
		Source: record.Source, ID: record.RegistrationID, Withdrawn: record.Active != nil && !*record.Active,
	}
	if registration.Source == "" {
		registration.Source = LiveRegistrationManual
	}
	return registration
}

// record converts a validated registration to its stored form.
func (store LiveSessionFile) record(registration LiveSessionRegistration) liveSessionRecord {
	return liveSessionRecord{
		Provider: store.provider, ClaudeSessionID: string(registration.ClaudeSessionID),
		CodexThreadID: string(registration.Codex.Thread), CodexSocket: registration.Codex.SocketPath,
		Peers: registration.AllowedPeers, Channels: registration.Channels, RegisteredAt: registration.RegisteredAt.UTC(),
		Source: registration.Source, RegistrationID: registration.ID, Active: activeFlag(registration),
	}
}

// validate checks peers, channels, and the provider target the channels need.
func (store LiveSessionFile) validate(registration LiveSessionRegistration) error {
	if !registration.AllowedPeers.Valid() {
		return errors.New("name at least one peer whose messages may be pushed into the session")
	}
	if !supportedLiveChannels(store.provider, registration.Channels) {
		return fmt.Errorf("channels %v are not available for %s", registration.Channels, store.provider)
	}
	if !validLiveSource(registration) {
		return errors.New("live session registration has an unknown source or a malformed registration ID")
	}
	return validateLiveTarget(store.provider, registration)
}

// checkCodexSocket confirms the registered daemon socket is owner-only,
// directly or through one symlink the user owns.
func checkCodexSocket(registration LiveSessionRegistration) error {
	if !slices.Contains(registration.Channels, LiveChannelCodex) {
		return nil
	}
	if _, err := (livesession.LinkedOwnerOnlySocket{}).Resolve(registration.Codex.SocketPath); err != nil {
		return fmt.Errorf("Codex app-server socket: %w", err)
	}
	return nil
}

// activeFlag stores "active": false for a withdrawn registration and
// omits the field otherwise.
func activeFlag(registration LiveSessionRegistration) *bool {
	if !registration.Withdrawn {
		return nil
	}
	active := false
	return &active
}

// checkCodexSocketWhenActive checks the daemon socket unless the
// registration is being withdrawn, which must work after the daemon exits.
func checkCodexSocketWhenActive(registration LiveSessionRegistration) error {
	if registration.Withdrawn {
		return nil
	}
	return checkCodexSocket(registration)
}

// validLiveSource accepts a manual registration without an ID and a
// self-registration with a well-formed one.
func validLiveSource(registration LiveSessionRegistration) bool {
	if registration.Source == LiveRegistrationSelf {
		return registration.ID.valid()
	}
	return registration.Source.valid() && registration.ID == "" && !registration.Withdrawn
}

// validateLiveTarget re-parses the provider target, so only values the
// registration command would accept are ever used.
func validateLiveTarget(provider relay.AgentClient, registration LiveSessionRegistration) error {
	if provider == relay.ClientClaude && slices.ContainsFunc(registration.Channels, isClaudeSessionChannel) {
		if _, err := replydelivery.ParseWorkingSessionID(string(registration.ClaudeSessionID)); err != nil {
			return fmt.Errorf("Claude session ID: %w", err)
		}
	}
	if slices.Contains(registration.Channels, LiveChannelCodex) {
		if _, err := livesession.ParseCodexThreadID(string(registration.Codex.Thread)); err != nil || !registration.Codex.Valid() {
			return errors.New("the Codex channel needs a thread ID and the absolute path of the app-server control socket")
		}
	}
	return nil
}
