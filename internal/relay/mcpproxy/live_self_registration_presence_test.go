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

// TestPresenceWithdrawsAndRestoresTheOwnRegistration clears the
// registration while no window is open and puts it back when one is.
func TestPresenceWithdrawsAndRestoresTheOwnRegistration(t *testing.T) {
	registration, store := newTestSelfRegistration(t, 0)
	open := false
	registration.presence = scriptedPresence{open: &open}
	own, _ := registration.register(t.Context())
	registration.applyPresence(own)
	if _, err := store.CurrentRegistration(); !errors.Is(err, replydelivery.ErrNoLiveSession) {
		t.Fatalf("registration kept without a window: %v", err)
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
