// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"errors"
	"testing"

	"app/internal/relay/replydelivery"
)

// scriptedPresence reports whether the session is open from a flag.
type scriptedPresence struct{ open *bool }

// Present returns the flag.
func (presence scriptedPresence) Present(LiveSessionRegistration) (bool, error) {
	return *presence.open, nil
}

// TestPresenceWithdrawsAndRestoresTheOwnRegistration marks the
// registration withdrawn while no window is open, so it reads as none but
// stays stored, and re-activates it when a window is open again.
func TestPresenceWithdrawsAndRestoresTheOwnRegistration(t *testing.T) {
	registration, store := newTestSelfRegistration(t, 0)
	open := false
	registration.presence = scriptedPresence{open: &open}
	own, _ := registration.register(t.Context())
	registration.applyPresence(own)
	stored, storedErr := store.storedRegistration()
	if _, err := store.CurrentRegistration(); !errors.Is(err, replydelivery.ErrNoLiveSession) || storedErr != nil || !stored.Withdrawn {
		t.Fatalf("not withdrawn: %v, stored %+v, %v", err, stored, storedErr)
	}
	open = true
	registration.applyPresence(own)
	if current, err := store.CurrentRegistration(); err != nil || current.ID != own.ID {
		t.Fatalf("registration not restored: %+v, %v", current, err)
	}
}

// TestPresenceNeverDisplacesALaterRegistration leaves a registration
// written while this one was withdrawn.
func TestPresenceNeverDisplacesALaterRegistration(t *testing.T) {
	registration, store := newTestSelfRegistration(t, 0)
	open := true
	registration.presence = scriptedPresence{open: &open}
	own := LiveSessionRegistration{ClaudeSessionID: "3f1c2a4e-1111-4222-8333-944455556666", AllowedPeers: replydelivery.PeerAllowlist{12}, ID: registration.id}
	manual := LiveSessionRegistration{ClaudeSessionID: "9a9a9a9a-1111-4222-8333-944455556666", AllowedPeers: replydelivery.PeerAllowlist{7}}
	if err := store.RegisterLiveSession(manual); err != nil {
		t.Fatal(err)
	}
	registration.applyPresence(own)
	if current, err := store.CurrentRegistration(); err != nil || current.ClaudeSessionID != manual.ClaudeSessionID {
		t.Fatalf("later registration displaced: %+v, %v", current, err)
	}
}

// TestRestoreNeverUndoesAManualClear brings nothing back after the user
// cleared a withdrawn registration.
func TestRestoreNeverUndoesAManualClear(t *testing.T) {
	registration, store := newTestSelfRegistration(t, 0)
	open := false
	registration.presence = scriptedPresence{open: &open}
	own, _ := registration.register(t.Context())
	registration.applyPresence(own)
	if err := store.ClearLiveSession(); err != nil {
		t.Fatal(err)
	}
	open = true
	registration.applyPresence(own)
	if _, err := store.storedRegistration(); !errors.Is(err, replydelivery.ErrNoLiveSession) {
		t.Fatalf("cleared registration restored: %v", err)
	}
}

// TestRestoreNeedsTheOwnID leaves another bridge's withdrawn registration
// withdrawn.
func TestRestoreNeedsTheOwnID(t *testing.T) {
	first, store := newTestSelfRegistration(t, 0)
	own, _ := first.register(t.Context())
	if err := store.WithdrawOwnLiveSession(own); err != nil {
		t.Fatal(err)
	}
	other := own
	other.ID, _ = newLiveRegistrationID()
	if err := store.RestoreOwnLiveSession(other); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CurrentRegistration(); !errors.Is(err, replydelivery.ErrNoLiveSession) {
		t.Fatalf("restored by another bridge: %v", err)
	}
}
