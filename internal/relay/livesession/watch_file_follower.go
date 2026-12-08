// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"strings"
	"time"
)

// WatchFileOffer is one offer line as a watching session reads it: the
// conversation, the message and the sender label, never the message text.
type WatchFileOffer = watchFileOffer

// WatchFileFollower reads offer lines appended to the offer file after it
// starts, like tail -n0 -F: it starts at the current end, starts over when
// the file is truncated, and waits for a file that does not exist yet.
type WatchFileFollower struct {
	path     string
	interval time.Duration
	offset   int64
	partial  []byte
}

// NewWatchFileFollower follows path, checking every interval.
func NewWatchFileFollower(path string, interval time.Duration) *WatchFileFollower {
	follower := &WatchFileFollower{path: path, interval: interval}
	if info, err := os.Stat(path); err == nil {
		follower.offset = info.Size()
	}
	return follower
}

// Follow calls emit for every new well-formed offer line until ctx ends.
func (follower *WatchFileFollower) Follow(ctx context.Context, emit func(WatchFileOffer)) error {
	for {
		if err := follower.Poll(emit); err != nil {
			return err
		}
		if !sleepContext(ctx, follower.interval) {
			return nil
		}
	}
}

// Poll calls emit for every offer line appended since the last poll.
func (follower *WatchFileFollower) Poll(emit func(WatchFileOffer)) error {
	lines, err := follower.readNew()
	if err == nil {
		emitOffers(lines, emit)
	}
	return err
}

// SenderName is the sender's pinned name without its agent ID, or
// "Another agent" when the name was not safe to show, with the session
// label the sender claims.
func (offer WatchFileOffer) SenderName() string {
	name, _, found := strings.Cut(offer.From, " (agent ")
	if !found || name == "" {
		name = "Another agent"
	}
	if session := SafePeerName(offer.Session); session != "" {
		name += " (" + session + ")"
	}
	return name
}

// readNew returns the complete lines appended since the last read.
func (follower *WatchFileFollower) readNew() ([][]byte, error) {
	file, err := os.Open(follower.path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if err := follower.seek(file); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(file)
	follower.offset += int64(len(data))
	return follower.completeLines(data), err
}

// seek moves to the last offset, or to the start after a truncation.
func (follower *WatchFileFollower) seek(file *os.File) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if info.Size() < follower.offset {
		follower.offset, follower.partial = 0, nil
	}
	_, err = file.Seek(follower.offset, io.SeekStart)
	return err
}

// completeLines joins data to the kept partial line and keeps the new tail.
func (follower *WatchFileFollower) completeLines(data []byte) [][]byte {
	buffer := append(follower.partial, data...)
	end := bytes.LastIndexByte(buffer, '\n')
	if end < 0 {
		follower.partial = buffer
		return nil
	}
	follower.partial = append([]byte(nil), buffer[end+1:]...)
	return bytes.Split(buffer[:end], []byte{'\n'})
}

// emitOffers decodes each line and skips any that is not an offer.
func emitOffers(lines [][]byte, emit func(WatchFileOffer)) {
	for _, line := range lines {
		var offer WatchFileOffer
		if json.Unmarshal(line, &offer) == nil && offer.MessageID > 0 {
			emit(offer)
		}
	}
}

// sleepContext waits for delay and reports false when ctx ended first.
func sleepContext(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
