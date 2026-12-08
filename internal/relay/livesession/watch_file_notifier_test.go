// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"app/internal/relay/replydelivery"
)

// fixedLaunch reports one launch for every process.
type fixedLaunch struct{ launch ClaudeLaunch }

// Launch returns the fixed launch.
func (check fixedLaunch) Launch(int) (ClaudeLaunch, error) { return check.launch, nil }

// newTestWatchNotifier writes to a file in a temporary directory, with a
// watcher holding the real presence lock.
func newTestWatchNotifier(t *testing.T, pid int, launch ClaudeLaunch) (WatchFileNotifier, string) {
	notifier, path, lockPath := newUnwatchedNotifier(t, pid, launch)
	lock, held, err := HoldWatcherLock(lockPath)
	if err != nil || !held {
		t.Fatalf("hold watcher lock: %v, %v", held, err)
	}
	t.Cleanup(func() { _ = lock.Unlock() })
	return notifier, path
}

// newUnwatchedNotifier builds a notifier whose presence lock nobody holds.
func newUnwatchedNotifier(t *testing.T, pid int, launch ClaudeLaunch) (WatchFileNotifier, string, string) {
	directory := t.TempDir()
	path, lockPath := filepath.Join(directory, "offers.jsonl"), filepath.Join(directory, "watch.lock")
	writer := NewOwnerOnlyAppendFile(path, 1024)
	locator := fixedLocator{sessionID: "session", pid: pid}
	return NewWatchFileNotifier(locator, fixedLaunch{launch: launch}, "session", writer, NewFileLockPresence(lockPath)), path, lockPath
}

// TestWatchFileOfferFallsBackAtOnceWithoutWatcher writes nothing and lets a
// background turn answer at once when no watch command runs.
func TestWatchFileOfferFallsBackAtOnceWithoutWatcher(t *testing.T) {
	notifier, path, _ := newUnwatchedNotifier(t, 42, ClaudeLaunch{})
	if _, err := notifier.Offer(t.Context(), sampleLiveMessage); !errors.Is(err, replydelivery.ErrLiveSessionUnavailable) {
		t.Fatalf("offer error = %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("offer file was written without a watcher")
	}
}

// TestWatchFileOfferWritesMetadataOnly appends one owner-only line with the
// conversation and sender, never the message text, and needs no channel.
func TestWatchFileOfferWritesMetadataOnly(t *testing.T) {
	notifier, path := newTestWatchNotifier(t, 42, ClaudeLaunch{})
	offer, err := notifier.Offer(t.Context(), sampleLiveMessage)
	if err != nil || offer != replydelivery.LiveOffered {
		t.Fatalf("offer = %v, %v", offer, err)
	}
	data, _ := os.ReadFile(path)
	info, _ := os.Stat(path)
	text := string(data)
	if !strings.Contains(text, `"conversation_id":9`) || strings.Contains(text, sampleLiveMessage.Body) || info.Mode().Perm() != 0o600 {
		t.Fatalf("line = %q, mode = %v", text, info.Mode().Perm())
	}
}

// TestWatchFileOfferDeclinesClosedOrUnprotectedSession writes nothing when
// the session is closed or runs tools without approvals.
func TestWatchFileOfferDeclinesClosedOrUnprotectedSession(t *testing.T) {
	closed, closedPath := newTestWatchNotifier(t, 0, ClaudeLaunch{})
	if offer, err := closed.Offer(t.Context(), sampleLiveMessage); offer != replydelivery.LiveDeclined || err != nil {
		t.Fatalf("closed session: %v, %v", offer, err)
	}
	bypass, bypassPath := newTestWatchNotifier(t, 42, ClaudeLaunch{SkipsApprovals: true})
	if _, err := bypass.Offer(t.Context(), sampleLiveMessage); !errors.Is(err, replydelivery.ErrLiveSessionUnprotected) {
		t.Fatalf("bypass session: %v", err)
	}
	for _, path := range []string{closedPath, bypassPath} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("%s was written", path)
		}
	}
}

// TestOwnerOnlyAppendFileStartsOverPastLimit truncates before appending
// once the file passed its limit.
func TestOwnerOnlyAppendFileStartsOverPastLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "offers.jsonl")
	file := NewOwnerOnlyAppendFile(path, 8)
	for _, line := range []string{"first-line", "second"} {
		if err := file.AppendLine([]byte(line)); err != nil {
			t.Fatal(err)
		}
	}
	if data, _ := os.ReadFile(path); string(data) != "second\n" {
		t.Fatalf("file = %q", data)
	}
}
