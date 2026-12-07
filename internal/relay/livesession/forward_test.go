// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build unix

package livesession

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"

	"app/internal/relay/replydelivery"
)

// recordingNotifier keeps offers and answers with a scripted result.
type recordingNotifier struct {
	mu     sync.Mutex
	answer replydelivery.LiveOffer
	offers []replydelivery.LiveMessage
}

// Offer records the message.
func (notifier *recordingNotifier) Offer(_ context.Context, message replydelivery.LiveMessage) (replydelivery.LiveOffer, error) {
	notifier.mu.Lock()
	defer notifier.mu.Unlock()
	notifier.offers = append(notifier.offers, message)
	return notifier.answer, nil
}

// fixedLocator reports one PID for one session ID.
type fixedLocator struct {
	sessionID string
	pid       int
}

// OwnerPID returns the PID for the known session, else 0.
func (locator fixedLocator) OwnerPID(sessionID string) (int, error) {
	if sessionID != locator.sessionID {
		return 0, nil
	}
	return locator.pid, nil
}

// serveListener starts a listener for pid 4242 in a short owner-only
// directory and returns the socket path function and the session's notifier.
func serveListener(t *testing.T) (ClaudeSocketPath, *recordingNotifier) {
	t.Helper()
	directory := shortTempDir(t)
	path := func(pid int) string { return filepath.Join(directory, "live-"+strconv.Itoa(pid)+".sock") }
	listener, err := ListenOwnerOnly(path(4242))
	if err != nil {
		t.Fatal(err)
	}
	notifier := &recordingNotifier{answer: replydelivery.LiveOffered}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go NewLiveSessionListener(notifier).Serve(ctx, listener)
	return path, notifier
}

// shortTempDir returns a fresh owner-only directory with a short path,
// because Unix socket paths are limited to about 100 bytes.
func shortTempDir(t *testing.T) string {
	t.Helper()
	directory, err := os.MkdirTemp("", "ls")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(directory) })
	return directory
}

// TestRouterForwardsToTheRegisteredSessionsBridge delivers the message
// intact through the owner-only socket of the session's own bridge.
func TestRouterForwardsToTheRegisteredSessionsBridge(t *testing.T) {
	path, session := serveListener(t)
	router := NewClaudeSessionRouter(fixedLocator{sessionID: "registered", pid: 4242}, "registered", path, OwnerOnlySocket{})
	offer, err := router.Offer(t.Context(), sampleLiveMessage)
	if err != nil || offer != replydelivery.LiveOffered {
		t.Fatalf("offer = %v, %v", offer, err)
	}
	session.mu.Lock()
	defer session.mu.Unlock()
	if len(session.offers) != 1 || session.offers[0] != sampleLiveMessage {
		t.Fatalf("session received %+v", session.offers)
	}
	if info, err := os.Stat(path(4242)); err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("socket mode = %v, %v", info, err)
	}
}

// TestRouterDeclinesWhenTheSessionIsNotOpen never pushes into another
// session: an unknown or closed session declines without an error.
func TestRouterDeclinesWhenTheSessionIsNotOpen(t *testing.T) {
	path, session := serveListener(t)
	router := NewClaudeSessionRouter(fixedLocator{sessionID: "other", pid: 4242}, "registered", path, OwnerOnlySocket{})
	if offer, err := router.Offer(t.Context(), sampleLiveMessage); err != nil || offer != replydelivery.LiveDeclined {
		t.Fatalf("offer = %v, %v", offer, err)
	}
	missing := NewClaudeSessionRouter(fixedLocator{sessionID: "registered", pid: 7}, "registered", path, OwnerOnlySocket{})
	if offer, err := missing.Offer(t.Context(), sampleLiveMessage); err == nil || offer != replydelivery.LiveDeclined {
		t.Fatalf("offer to a bridge without a listener = %v, %v", offer, err)
	}
	if len(session.offers) != 0 {
		t.Fatal("an unregistered session received the message")
	}
}

// TestListenOwnerOnlyRefusesASocketInUse keeps a second bridge for the same
// Claude process from taking over a live listener.
func TestListenOwnerOnlyRefusesASocketInUse(t *testing.T) {
	path, _ := serveListener(t)
	if _, err := ListenOwnerOnly(path(4242)); err == nil {
		t.Fatal("second listener replaced a live one")
	}
}

// failingNotifier always fails.
type failingNotifier struct{}

// Offer returns an error.
func (failingNotifier) Offer(context.Context, replydelivery.LiveMessage) (replydelivery.LiveOffer, error) {
	return replydelivery.LiveDeclined, errors.New("notify-send not found")
}

// TestFanOutKeepsPrimaryAnswerWhenExtraFails ignores a failed desktop signal.
func TestFanOutKeepsPrimaryAnswerWhenExtraFails(t *testing.T) {
	primary := &recordingNotifier{answer: replydelivery.LiveOffered}
	offer, err := NewFanOutNotifier(primary, failingNotifier{}).Offer(t.Context(), sampleLiveMessage)
	if err != nil || offer != replydelivery.LiveOffered {
		t.Fatalf("offer = %v, %v", offer, err)
	}
}
