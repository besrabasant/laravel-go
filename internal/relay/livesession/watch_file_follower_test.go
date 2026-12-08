// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// appendLines appends raw text to the offer file.
func appendLines(t *testing.T, path, text string) {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := file.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

// messageIDs reads once and returns the emitted message IDs.
func messageIDs(t *testing.T, follower *WatchFileFollower) []int64 {
	lines, err := follower.readNew()
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	emitOffers(lines, func(offer WatchFileOffer) { ids = append(ids, offer.MessageID) })
	return ids
}

// TestFollowerReadsOnlyNewCompleteLines skips lines written before it
// started and waits for a line's newline.
func TestFollowerReadsOnlyNewCompleteLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "offers.jsonl")
	appendLines(t, path, `{"message_id":1}`+"\n")
	follower := NewWatchFileFollower(path, time.Millisecond)
	appendLines(t, path, `{"message_id":2}`+"\n"+`{"message_id":3}`)
	if ids := messageIDs(t, follower); len(ids) != 1 || ids[0] != 2 {
		t.Fatalf("ids = %v", ids)
	}
	appendLines(t, path, "\n")
	if ids := messageIDs(t, follower); len(ids) != 1 || ids[0] != 3 {
		t.Fatalf("ids after newline = %v", ids)
	}
}

// TestFollowerStartsOverAfterTruncation reads a file that was started over.
func TestFollowerStartsOverAfterTruncation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "offers.jsonl")
	appendLines(t, path, `{"message_id":1}`+"\n"+`{"message_id":2}`+"\n")
	follower := NewWatchFileFollower(path, time.Millisecond)
	if err := os.WriteFile(path, []byte(`{"message_id":9}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if ids := messageIDs(t, follower); len(ids) != 1 || ids[0] != 9 {
		t.Fatalf("ids = %v", ids)
	}
}
