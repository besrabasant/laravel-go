// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"app/internal/relay"
	"app/internal/relay/replydelivery"
)

// TestWorkingSessionRegistrationStoresResolvedDirectoryOwnerOnly registers
// through a symlink and stores the resolved directory, peers, and time in a
// 0600 file.
func TestWorkingSessionRegistrationStoresResolvedDirectoryOwnerOnly(t *testing.T) {
	store := newTestWorkingSessionFile(t)
	target, link := symlinkedDirectory(t)
	registered := forkTestSession
	registered.Directory, registered.RegisteredAt = link, time.Unix(1700000000, 0).UTC()
	if err := store.RegisterWorkingSession(registered); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.CurrentWorkingSession()
	if err != nil || loaded.Directory != target || loaded.ID != registered.ID || !slices.Equal(loaded.AllowedPeers, registered.AllowedPeers) || !loaded.RegisteredAt.Equal(registered.RegisteredAt) {
		t.Fatalf("loaded = %+v, %v; want directory %q", loaded, err, target)
	}
	assertOwnerOnly(t, store.path)
}

// TestWorkingSessionRegistrationRejectsUnusableInput requires an absolute
// path to an existing directory and at least one valid peer.
func TestWorkingSessionRegistrationRejectsUnusableInput(t *testing.T) {
	store := newTestWorkingSessionFile(t)
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, directory := range []string{"relative/project", "", filepath.Join(t.TempDir(), "gone"), file} {
		assertRegistrationRejected(t, store, replydelivery.WorkingSession{ID: forkTestSession.ID, Directory: directory, AllowedPeers: forkTestSession.AllowedPeers})
	}
	for _, peers := range []replydelivery.PeerAllowlist{nil, {0}, {12, -1}} {
		assertRegistrationRejected(t, store, replydelivery.WorkingSession{ID: forkTestSession.ID, Directory: t.TempDir(), AllowedPeers: peers})
	}
	if _, err := os.Stat(store.path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a rejected registration was stored")
	}
}

// registrationTampers each make a stored registration unusable: an option
// in place of a session ID, another provider, or no named peer.
var registrationTampers = []func(*workingSessionRecord){
	func(record *workingSessionRecord) { record.SessionID = "--dangerously-skip-permissions" },
	func(record *workingSessionRecord) { record.Provider = relay.ClientCodex },
	func(record *workingSessionRecord) { record.Peers = nil },
}

// TestWorkingSessionLookupReportsTypedFailures maps a cleared registration,
// a removed directory, a tampered session ID, another provider's file, and
// a file without peers.
func TestWorkingSessionLookupReportsTypedFailures(t *testing.T) {
	store := newTestWorkingSessionFile(t)
	assertLookupError(t, store, replydelivery.ErrNoWorkingSession)
	directory := resolvedTempDir(t)
	writeWorkingSessionRecord(t, store, validWorkingSessionRecord(directory))
	if err := os.Remove(directory); err != nil {
		t.Fatal(err)
	}
	assertLookupError(t, store, replydelivery.ErrWorkingDirectoryMissing)
	for _, tamper := range registrationTampers {
		record := validWorkingSessionRecord(resolvedTempDir(t))
		tamper(&record)
		writeWorkingSessionRecord(t, store, record)
		assertInvalidRegistration(t, store)
	}
}

// TestWorkingSessionLookupRefusesDirectoryThatResolvesElsewhere stores a
// path that is now a symlink, as when a directory is swapped after
// registration; the core journals it as an invalid registration.
func TestWorkingSessionLookupRefusesDirectoryThatResolvesElsewhere(t *testing.T) {
	store := newTestWorkingSessionFile(t)
	_, link := symlinkedDirectory(t)
	writeWorkingSessionRecord(t, store, validWorkingSessionRecord(link))
	_, err := store.CurrentWorkingSession()
	if !errors.Is(err, errWorkingDirectoryMoved) {
		t.Fatalf("lookup error = %v, want moved directory", err)
	}
	assertInvalidRegistration(t, store)
}

// TestClearWorkingSessionIsIdempotent removes the file and tolerates repeats.
func TestClearWorkingSessionIsIdempotent(t *testing.T) {
	store := newTestWorkingSessionFile(t)
	writeWorkingSessionRecord(t, store, validWorkingSessionRecord(resolvedTempDir(t)))
	if store.ClearWorkingSession() != nil || store.ClearWorkingSession() != nil {
		t.Fatal("clearing a working session failed")
	}
	assertLookupError(t, store, replydelivery.ErrNoWorkingSession)
}

// newTestWorkingSessionFile returns a Claude store in a temporary directory.
func newTestWorkingSessionFile(t *testing.T) WorkingSessionFile {
	t.Helper()
	return newWorkingSessionFile(filepath.Join(t.TempDir(), "install.working-session.json"), relay.ClientClaude)
}

// validWorkingSessionRecord is a Claude record for directory naming peer 12.
func validWorkingSessionRecord(directory string) workingSessionRecord {
	return workingSessionRecord{Provider: relay.ClientClaude, SessionID: string(forkTestSession.ID), Directory: directory, Peers: forkTestSession.AllowedPeers}
}

// resolvedTempDir returns a temporary directory with its symlinks resolved,
// as registration would store it (macOS temp paths contain a symlink).
func resolvedTempDir(t *testing.T) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

// symlinkedDirectory returns a resolved directory and a symlink to it.
func symlinkedDirectory(t *testing.T) (target, link string) {
	t.Helper()
	target = resolvedTempDir(t)
	link = filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	return target, link
}

// writeWorkingSessionRecord stores a record directly, as a tampering or
// older process would, bypassing registration checks.
func writeWorkingSessionRecord(t *testing.T, store WorkingSessionFile, record workingSessionRecord) {
	t.Helper()
	encoded, err := json.Marshal(record)
	if err != nil || writeOwnerOnlyFile(store.path, encoded) != nil {
		t.Fatalf("store working session record: %v", err)
	}
}

// assertRegistrationRejected checks a registration attempt fails.
func assertRegistrationRejected(t *testing.T, store WorkingSessionFile, session replydelivery.WorkingSession) {
	t.Helper()
	if err := store.RegisterWorkingSession(session); err == nil {
		t.Errorf("registration %+v accepted", session)
	}
}

// assertLookupError checks the lookup fails with the given sentinel.
func assertLookupError(t *testing.T, store WorkingSessionFile, want error) {
	t.Helper()
	if _, err := store.CurrentWorkingSession(); !errors.Is(err, want) {
		t.Fatalf("lookup error = %v, want %v", err, want)
	}
}

// assertInvalidRegistration checks the lookup fails without matching either
// sentinel, which the core journals as an invalid registration.
func assertInvalidRegistration(t *testing.T, store WorkingSessionFile) {
	t.Helper()
	_, err := store.CurrentWorkingSession()
	if err == nil || errors.Is(err, replydelivery.ErrNoWorkingSession) || errors.Is(err, replydelivery.ErrWorkingDirectoryMissing) {
		t.Fatalf("invalid registration lookup error = %v", err)
	}
}
