// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relaycounts

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"app/internal/relay/livecounts"
)

// countsEventStream is the server-sent events adapter for live counts. It
// writes, on one goroutine so writes never interleave:
//
//	retry: 3000
//
//	event: counts
//	id: 1
//	data: {"pendingDeliveries":2,"pendingRequests":1,"pendingEnrollments":0}
//
//	: keepalive
//
// Each write goes to a writer that flushes it to the client at once.
type countsEventStream struct {
	w         io.Writer
	keepAlive time.Duration
	sequence  uint64
}

// newCountsEventStream returns a stream writing to w with a keep-alive
// comment every keepAlive.
func newCountsEventStream(w io.Writer, keepAlive time.Duration) *countsEventStream {
	return &countsEventStream{w: w, keepAlive: keepAlive}
}

// Run writes the reconnect delay, then one event per update and keep-alive
// comments, until ctx ends or updates closes. A write error (the client left)
// is returned.
func (s *countsEventStream) Run(ctx context.Context, updates <-chan livecounts.Counts) error {
	if err := s.write("retry: 3000\n\n"); err != nil {
		return err
	}
	ticker := time.NewTicker(s.keepAlive)
	defer ticker.Stop()
	for {
		if done, err := s.next(ctx, updates, ticker.C); done || err != nil {
			return err
		}
	}
}

// next writes whatever comes first; it reports done when the stream ends.
func (s *countsEventStream) next(ctx context.Context, updates <-chan livecounts.Counts, ticks <-chan time.Time) (bool, error) {
	select {
	case <-ctx.Done():
		return true, nil
	case counts, open := <-updates:
		if !open {
			return true, nil
		}
		return false, s.writeCounts(counts)
	case <-ticks:
		return false, s.write(": keepalive\n\n")
	}
}

// writeCounts writes one counts event with the next sequence number as id.
func (s *countsEventStream) writeCounts(counts livecounts.Counts) error {
	data, err := json.Marshal(counts)
	if err != nil {
		return fmt.Errorf("encode live relay counts: %w", err)
	}
	s.sequence++
	return s.write(fmt.Sprintf("event: counts\nid: %d\ndata: %s\n\n", s.sequence, data))
}

// write sends text to the client.
func (s *countsEventStream) write(text string) error {
	_, err := io.WriteString(s.w, text)
	return err
}
