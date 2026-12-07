// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"app/internal/relay"
	"app/internal/relay/replydelivery"
)

// TestWorkingSessionRegistrationRoundTripsOwnerOnly stores a cleaned
// directory with the registration time in a 0600 file.
func TestWorkingSessionRegistrationRoundTripsOwnerOnly(t *testing.T) {
	store := newTestWorkingSessions(t)
	directory := t.TempDir()
	registered := replydelivery.WorkingSession{ID: forkTestSession.ID, Directory: directory + "/./", RegisteredAt: time.Unix(1700000000, 0).UTC()}
	if err := store.RegisterWorkingSession(registered); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.CurrentWorkingSession()
	registered.Directory = directory
	if err != nil || loaded != registered {
		t.Fatalf("loaded = %+v, %v; want %+v", loaded, err, registered)
	}
	assertOwnerOnly(t, store.path)
}

// TestWorkingSessionRegistrationRejectsUnusableDirectories requires an
// absolute path to an existing directory.
func TestWorkingSessionRegistrationRejectsUnusableDirectories(t *testing.T) {
	store := newTestWorkingSessions(t)
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, directory := range []string{"relative/project", "", filepath.Join(t.TempDir(), "gone"), file} {
		if err := store.RegisterWorkingSession(replydelivery.WorkingSession{ID: forkTestSession.ID, Directory: directory}); err == nil {
			t.Errorf("directory %q accepted", directory)
		}
	}
	if _, err := os.Stat(store.path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a rejected registration was stored")
	}
}

// TestWorkingSessionLookupReportsTypedFailures maps a cleared registration,
// a removed directory, a tampered session ID, and another provider's file.
func TestWorkingSessionLookupReportsTypedFailures(t *testing.T) {
	store := newTestWorkingSessions(t)
	assertLookupError(t, store, replydelivery.ErrNoWorkingSession)
	directory := t.TempDir()
	writeWorkingSessionRecord(t, store, workingSessionRecord{Provider: relay.ClientClaude, SessionID: string(forkTestSession.ID), Directory: directory})
	if err := os.Remove(directory); err != nil {
		t.Fatal(err)
	}
	assertLookupError(t, store, replydelivery.ErrWorkingDirectoryMissing)
	writeWorkingSessionRecord(t, store, workingSessionRecord{Provider: relay.ClientClaude, SessionID: "--dangerously-skip-permissions", Directory: t.TempDir()})
	assertInvalidRegistration(t, store)
	writeWorkingSessionRecord(t, store, workingSessionRecord{Provider: relay.ClientCodex, SessionID: string(forkTestSession.ID), Directory: t.TempDir()})
	assertInvalidRegistration(t, store)
}

// TestClearWorkingSessionIsIdempotent removes the file and tolerates repeats.
func TestClearWorkingSessionIsIdempotent(t *testing.T) {
	store := newTestWorkingSessions(t)
	writeWorkingSessionRecord(t, store, workingSessionRecord{Provider: relay.ClientClaude, SessionID: string(forkTestSession.ID), Directory: t.TempDir()})
	if store.ClearWorkingSession() != nil || store.ClearWorkingSession() != nil {
		t.Fatal("clearing a working session failed")
	}
	assertLookupError(t, store, replydelivery.ErrNoWorkingSession)
}

// newTestWorkingSessions returns a Claude store in a temporary directory.
func newTestWorkingSessions(t *testing.T) fileWorkingSessions {
	t.Helper()
	return newFileWorkingSessions(filepath.Join(t.TempDir(), "install.working-session.json"), relay.ClientClaude)
}

// writeWorkingSessionRecord stores a record directly, as a tampering or
// older process would, bypassing registration checks.
func writeWorkingSessionRecord(t *testing.T, store fileWorkingSessions, record workingSessionRecord) {
	t.Helper()
	encoded, err := json.Marshal(record)
	if err != nil || writeOwnerOnlyFile(store.path, encoded) != nil {
		t.Fatalf("store working session record: %v", err)
	}
}

// assertLookupError checks the lookup fails with the given sentinel.
func assertLookupError(t *testing.T, store fileWorkingSessions, want error) {
	t.Helper()
	if _, err := store.CurrentWorkingSession(); !errors.Is(err, want) {
		t.Fatalf("lookup error = %v, want %v", err, want)
	}
}

// assertInvalidRegistration checks the lookup fails without matching either
// sentinel, which the core journals as an invalid registration.
func assertInvalidRegistration(t *testing.T, store fileWorkingSessions) {
	t.Helper()
	_, err := store.CurrentWorkingSession()
	if err == nil || errors.Is(err, replydelivery.ErrNoWorkingSession) || errors.Is(err, replydelivery.ErrWorkingDirectoryMissing) {
		t.Fatalf("invalid registration lookup error = %v", err)
	}
}
