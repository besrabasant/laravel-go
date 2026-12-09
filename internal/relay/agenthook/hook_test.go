// SPDX-License-Identifier: MIT
// Version: 1.0.0

package agenthook

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fixedOffers returns the same offers on every read.
type fixedOffers []Offer

// Recent returns the offers.
func (offers fixedOffers) Recent() ([]Offer, error) { return offers, nil }

// watching is a fixed watcher state.
type watching bool

// Watching returns the state.
func (state watching) Watching() bool { return bool(state) }

// fixedClock always returns one instant.
type fixedClock time.Time

// Now returns the instant.
func (clock fixedClock) Now() time.Time { return time.Time(clock) }

// newTestHook builds a hook over a real announced file in a temp directory.
func newTestHook(t *testing.T, offers fixedOffers, watcher watching, now time.Time) Hook {
	announced := AnnouncedFile{Path: filepath.Join(t.TempDir(), "announced.json")}
	return NewHook(offers, announced, watcher, fixedClock(now), "agent-relay watch --once")
}

// TestPreInvocationAnnouncesEachLiveOfferOnce names new senders once and
// skips offers past the claim timeout.
func TestPreInvocationAnnouncesEachLiveOfferOnce(t *testing.T) {
	now := time.Now()
	hook := newTestHook(t, fixedOffers{{MessageID: 1, Sender: "Codex", OfferedAt: now.Add(-time.Minute)}, {MessageID: 2, Sender: "Old", OfferedAt: now.Add(-time.Hour)}}, true, now)
	first, err := hook.PreInvocation()
	if err != nil || !strings.Contains(first, "Codex") || strings.Contains(first, "Old") {
		t.Fatalf("first = %q, %v", first, err)
	}
	if again, _ := hook.PreInvocation(); again != "" {
		t.Fatalf("announced twice: %q", again)
	}
}

// TestStopRestartsAStoppedWatcherOncePerTurn asks to start the watcher when
// none runs, and never continues a turn a stop hook already continued.
func TestStopRestartsAStoppedWatcherOncePerTurn(t *testing.T) {
	hook := newTestHook(t, nil, false, time.Now())
	if reason, _ := hook.Stop(false); !strings.Contains(reason, "watch --once") {
		t.Fatalf("reason = %q", reason)
	}
	if reason, _ := hook.Stop(true); reason != "" {
		t.Fatalf("continued twice: %q", reason)
	}
	if reason, _ := newTestHook(t, nil, true, time.Now()).Stop(false); reason != "" {
		t.Fatalf("continued with a running watcher: %q", reason)
	}
}
