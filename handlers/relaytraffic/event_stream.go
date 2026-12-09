// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relaytraffic

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"app/internal/relay/livetraffic"
)

// trafficEventStream is the server-sent events adapter for live traffic. It
// writes, on one goroutine so writes never interleave:
//
//	retry: 3000
//
//	event: routed
//	id: 1
//	data: {"messageId":7,"conversationId":3,"senderAgent":1,"senderSession":0,"targetSession":9,"recipients":[2]}
//
//	event: acknowledged
//	id: 2
//	data: {"messageId":7,"agent":2,"session":9}
//
//	: keepalive
type trafficEventStream struct {
	w         io.Writer
	keepAlive time.Duration
	sequence  uint64
}

// newTrafficEventStream returns a stream writing to w with a keep-alive
// comment every keepAlive.
func newTrafficEventStream(w io.Writer, keepAlive time.Duration) *trafficEventStream {
	return &trafficEventStream{w: w, keepAlive: keepAlive}
}

// Run writes the reconnect delay, then one event per traffic event and
// keep-alive comments, until ctx ends or events closes. A write error (the
// client left) is returned.
func (s *trafficEventStream) Run(ctx context.Context, events <-chan livetraffic.Event) error {
	if err := s.write("retry: 3000\n\n"); err != nil {
		return err
	}
	ticker := time.NewTicker(s.keepAlive)
	defer ticker.Stop()
	for {
		if done, err := s.next(ctx, events, ticker.C); done || err != nil {
			return err
		}
	}
}

// next writes whatever comes first; it reports done when the stream ends.
func (s *trafficEventStream) next(ctx context.Context, events <-chan livetraffic.Event, ticks <-chan time.Time) (bool, error) {
	select {
	case <-ctx.Done():
		return true, nil
	case event, open := <-events:
		if !open {
			return true, nil
		}
		return false, s.writeEvent(event)
	case <-ticks:
		return false, s.write(": keepalive\n\n")
	}
}

// writeEvent writes one event under its name with the next sequence number.
func (s *trafficEventStream) writeEvent(event livetraffic.Event) error {
	data, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("encode live relay traffic: %w", err)
	}
	s.sequence++
	return s.write(fmt.Sprintf("event: %s\nid: %d\ndata: %s\n\n", event.EventName(), s.sequence, data))
}

// write sends text to the client.
func (s *trafficEventStream) write(text string) error {
	_, err := io.WriteString(s.w, text)
	return err
}
