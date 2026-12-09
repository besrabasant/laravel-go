// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relaycounts

import (
	"context"
	"strings"
	"testing"
	"time"

	"app/internal/relay/livecounts"
)

// twoCountsEvents is the stream for two updates and a closed channel.
const twoCountsEvents = "retry: 3000\n\n" +
	"event: counts\nid: 1\ndata: {\"pendingDeliveries\":2,\"pendingRequests\":1,\"pendingEnrollments\":0}\n\n" +
	"event: counts\nid: 2\ndata: {\"pendingDeliveries\":1,\"pendingRequests\":1,\"pendingEnrollments\":0}\n\n"

// TestEventStreamWritesRetryThenNumberedCountsEvents checks the wire format
// and that a closed update channel ends the stream.
func TestEventStreamWritesRetryThenNumberedCountsEvents(t *testing.T) {
	updates := make(chan livecounts.Counts, 1)
	var out strings.Builder
	done := make(chan error, 1)
	go func() { done <- newCountsEventStream(&out, time.Hour).Run(context.Background(), updates) }()
	updates <- livecounts.Counts{PendingDeliveries: 2, PendingRequests: 1}
	updates <- livecounts.Counts{PendingDeliveries: 1, PendingRequests: 1}
	close(updates)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if want := twoCountsEvents; out.String() != want {
		t.Fatalf("stream = %q, want %q", out.String(), want)
	}
}

// TestEventStreamSendsKeepAliveAndStopsWithItsContext writes a comment while
// idle and returns once the request context ends.
func TestEventStreamSendsKeepAliveAndStopsWithItsContext(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	var out strings.Builder
	if err := newCountsEventStream(&out, 10*time.Millisecond).Run(ctx, make(chan livecounts.Counts)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), ": keepalive\n\n") {
		t.Fatalf("stream = %q, want a keep-alive comment", out.String())
	}
}
