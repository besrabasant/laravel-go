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

// newTestWatchNotifier writes to a file in a temporary directory.
func newTestWatchNotifier(t *testing.T, pid int, launch ClaudeLaunch) (WatchFileNotifier, string) {
	path := filepath.Join(t.TempDir(), "offers.jsonl")
	writer := NewOwnerOnlyAppendFile(path, 1024)
	return NewWatchFileNotifier(fixedLocator{sessionID: "session", pid: pid}, fixedLaunch{launch: launch}, "session", writer), path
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
