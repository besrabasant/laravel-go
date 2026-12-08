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
	"strings"
	"sync"
	"testing"

	"app/internal/relay/replydelivery"
)

// recordingNotifier keeps offers and answers with a scripted result.
type recordingNotifier struct {
	mu     sync.Mutex
	answer replydelivery.LiveOffer
	offers []replydelivery.LiveMessage
	notes  []string
}

// Offer records the message.
func (notifier *recordingNotifier) Offer(_ context.Context, message replydelivery.LiveMessage) (replydelivery.LiveOffer, error) {
	notifier.mu.Lock()
	defer notifier.mu.Unlock()
	notifier.offers = append(notifier.offers, message)
	return notifier.answer, nil
}

// WriteNote records the note.
func (notifier *recordingNotifier) WriteNote(_ context.Context, text string) error {
	notifier.mu.Lock()
	defer notifier.mu.Unlock()
	notifier.notes = append(notifier.notes, text)
	return nil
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
	token := writeTestToken(t, path(4242))
	notifier := &recordingNotifier{answer: replydelivery.LiveOffered}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go NewLiveSessionListener(notifier, token).Serve(ctx, listener)
	return path, notifier
}

// writeTestToken writes a fresh forwarding token beside socketPath.
func writeTestToken(t *testing.T, socketPath string) ForwardToken {
	t.Helper()
	token, err := NewForwardToken()
	if err != nil || WriteForwardToken(ForwardTokenPath(socketPath), token) != nil {
		t.Fatalf("token: %v", err)
	}
	return token
}

// channelsLaunch is a [ClaudeLaunchCheck] that reports whether channels are
// on, with approvals always on.
type channelsLaunch bool

// Launch returns the scripted answer.
func (launch channelsLaunch) Launch(int) (ClaudeLaunch, error) {
	return ClaudeLaunch{DevelopmentChannels: bool(launch)}, nil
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
	router := NewClaudeSessionRouter(fixedLocator{sessionID: "registered", pid: 4242}, channelsLaunch(true), "registered", path, OwnerOnlySocket{})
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

// unusableBridges are routers for an open session whose bridge does not
// listen, or whose process was started without channels.
func unusableBridges(path ClaudeSocketPath) []ClaudeSessionRouter {
	return []ClaudeSessionRouter{
		NewClaudeSessionRouter(fixedLocator{sessionID: "registered", pid: 7}, channelsLaunch(true), "registered", path, OwnerOnlySocket{}),
		NewClaudeSessionRouter(fixedLocator{sessionID: "registered", pid: 4242}, channelsLaunch(false), "registered", path, OwnerOnlySocket{}),
	}
}

// TestRouterDeclinesWhenTheSessionIsNotOpen never pushes into another
// session: an unknown or closed session declines without an error.
func TestRouterDeclinesWhenTheSessionIsNotOpen(t *testing.T) {
	path, session := serveListener(t)
	router := NewClaudeSessionRouter(fixedLocator{sessionID: "other", pid: 4242}, channelsLaunch(true), "registered", path, OwnerOnlySocket{})
	if offer, err := router.Offer(t.Context(), sampleLiveMessage); err != nil || offer != replydelivery.LiveDeclined {
		t.Fatalf("offer = %v, %v", offer, err)
	}
	for _, unavailable := range unusableBridges(path) {
		if _, err := unavailable.Offer(t.Context(), sampleLiveMessage); !errors.Is(err, replydelivery.ErrLiveSessionUnavailable) {
			t.Fatalf("offer without a usable bridge = %v", err)
		}
	}
	if len(session.offers) != 0 {
		t.Fatal("an unregistered session received the message")
	}
}

// TestForwardedOfferWithoutTheTokenIsRefused writes offers straight to the
// socket, as another local process could, and checks none reaches the
// session.
func TestForwardedOfferWithoutTheTokenIsRefused(t *testing.T) {
	path, session := serveListener(t)
	for _, token := range []string{"", strings.Repeat("0", 64)} {
		offer := newForwardedOffer(sampleLiveMessage, ForwardToken(token))
		answer, err := ForwardingNotifier{socketPath: path(4242), socket: OwnerOnlySocket{}}.exchange(t.Context(), offer)
		if err != nil || answer.Status != forwardRefused {
			t.Fatalf("token %q: answer %+v, %v", token, answer, err)
		}
	}
	if len(session.offers) != 0 {
		t.Fatal("an offer without the token reached the session")
	}
}

// TestForwardTokenFileMustBeOwnerOnly refuses a token file others can read.
func TestForwardTokenFileMustBeOwnerOnly(t *testing.T) {
	path := filepath.Join(shortTempDir(t), "t.token")
	if err := WriteForwardToken(path, "secret"); err != nil {
		t.Fatal(err)
	}
	if _, err := readForwardToken(path); err != nil {
		t.Fatalf("owner-only token refused: %v", err)
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := readForwardToken(path); err == nil {
		t.Fatal("world-readable token accepted")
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

// TestForwardStatusesKeepTheSentClass round-trips each notifier result
// through the wire status: only proven non-deliveries become not-sent.
func TestForwardStatusesKeepTheSentClass(t *testing.T) {
	cases := []struct {
		err       error
		notSent   bool
		uncertain bool
	}{
		{err: replydelivery.ErrLiveSessionUnavailable, notSent: true},
		{err: replydelivery.ErrLiveOfferNotSent, notSent: true},
		{err: errors.New("stdio write failed"), uncertain: true},
	}
	for _, test := range cases {
		_, err := forwardedAnswer{Status: statusFor(replydelivery.LiveDeclined, test.err)}.result()
		notSent := errors.Is(err, replydelivery.ErrLiveOfferNotSent) || errors.Is(err, replydelivery.ErrLiveSessionUnavailable)
		if notSent != test.notSent || (err != nil && !notSent) != test.uncertain {
			t.Errorf("%v: mapped to %v", test.err, err)
		}
	}
}
