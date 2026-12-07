// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"app/internal/relay"
	"app/internal/relay/replydelivery"
)

// scriptedLocator fails a set number of times, then finds session.
type scriptedLocator struct {
	failures *int
	session  replydelivery.WorkingSessionID
}

// LocateOwnSession counts down the scripted failures.
func (locator scriptedLocator) LocateOwnSession(context.Context) (LiveSessionRegistration, error) {
	if *locator.failures > 0 {
		*locator.failures--
		return LiveSessionRegistration{}, errors.New("not published yet")
	}
	return LiveSessionRegistration{ClaudeSessionID: locator.session}, nil
}

// newTestSelfRegistration registers session after failures misses in a
// fresh Claude registration file.
func newTestSelfRegistration(t *testing.T, failures int) (liveSelfRegistration, LiveSessionFile) {
	t.Helper()
	store := LiveSessionFile{path: filepath.Join(t.TempDir(), "live.json"), provider: relay.ClientClaude}
	locator := scriptedLocator{failures: &failures, session: "3f1c2a4e-1111-4222-8333-944455556666"}
	id, err := newLiveRegistrationID()
	if err != nil {
		t.Fatal(err)
	}
	return liveSelfRegistration{id: id, locate: locator, store: store, peers: replydelivery.PeerAllowlist{12}, now: time.Now,
		attempts: 3, retryDelay: time.Millisecond}, store
}

// TestSelfRegistrationUsesConfiguredPeersAndClearsOnExit retries until the
// session is published, stores the argument peers, and clears its own
// registration when the bridge stops.
func TestSelfRegistrationUsesConfiguredPeersAndClearsOnExit(t *testing.T) {
	registration, store := newTestSelfRegistration(t, 2)
	if _, err := registration.register(t.Context()); err != nil {
		t.Fatal(err)
	}
	current, _ := store.CurrentRegistration()
	if len(current.AllowedPeers) != 1 || current.AllowedPeers[0] != 12 {
		t.Fatalf("peers = %v", current.AllowedPeers)
	}
	stopped, cancel := context.WithCancel(t.Context())
	cancel()
	registration.run(stopped)
	if _, err := store.CurrentRegistration(); err == nil {
		t.Fatal("registration kept after the bridge stopped")
	}
}

// TestSelfRegistrationNeverReplacesAManualRegistration keeps the user's
// own registration and gives up after the attempts when nothing is found.
func TestSelfRegistrationNeverReplacesAManualRegistration(t *testing.T) {
	registration, store := newTestSelfRegistration(t, 0)
	manual := LiveSessionRegistration{ClaudeSessionID: "9a9a9a9a-1111-4222-8333-944455556666", AllowedPeers: replydelivery.PeerAllowlist{7}}
	if err := store.RegisterLiveSession(manual); err != nil {
		t.Fatal(err)
	}
	if _, err := registration.register(t.Context()); !errors.Is(err, errManualLiveSession) {
		t.Fatalf("replaced a manual registration: %v", err)
	}
	if current, err := store.CurrentRegistration(); err != nil || current.Source != LiveRegistrationManual || current.ClaudeSessionID != manual.ClaudeSessionID {
		t.Fatalf("manual registration changed: %+v, %v", current, err)
	}
	missing, _ := newTestSelfRegistration(t, 5)
	if _, err := missing.register(t.Context()); err == nil {
		t.Fatal("registered a session that was never found")
	}
}

// TestClearOwnRemovesOnlyTheSameBridgeStart leaves another bridge's later
// self-registration in place, even for the same session.
func TestClearOwnRemovesOnlyTheSameBridgeStart(t *testing.T) {
	first, store := newTestSelfRegistration(t, 0)
	own, err := first.register(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	second := first
	second.id, _ = newLiveRegistrationID()
	if _, err := second.register(t.Context()); err != nil || store.ClearOwnLiveSession(own) != nil {
		t.Fatalf("second bridge: %v", err)
	}
	if current, err := store.CurrentRegistration(); err != nil || current.ID != second.id {
		t.Fatalf("later self-registration cleared: %+v, %v", current, err)
	}
}
