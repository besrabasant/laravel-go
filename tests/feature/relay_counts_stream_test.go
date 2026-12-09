// SPDX-License-Identifier: MIT
// Version: 1.0.0

package feature_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"app/internal/relay"
	"app/services"
	"app/tests"
)

// TestCountsStreamStartsWithTheSnapshot opens the stream for a moment and
// checks its headers and first event, which carries counts only.
func TestCountsStreamStartsWithTheSnapshot(t *testing.T) {
	client := tests.NewTestClient(t)
	sendOneMessage(t, client.Context())
	brief := client.WithIP("127.0.0.1").WithContext(briefRequest(t, 300*time.Millisecond))
	response := brief.Get("/relay/counts/stream").AssertOK().
		AssertHeaderContains("Content-Type", "text/event-stream").
		AssertHeader("Cache-Control", "no-cache").AssertHeader("X-Accel-Buffering", "no")
	want := "retry: 3000\n\nevent: counts\nid: 1\ndata: {\"pendingDeliveries\":1,\"pendingRequests\":0,\"pendingEnrollments\":0}\n\n"
	if !strings.HasPrefix(response.Body, want) || strings.Contains(response.Body, "Codex") {
		t.Fatalf("stream = %q, want prefix %q and no names", response.Body, want)
	}
}

// TestCountsStreamRejectsNonLoopbackClients keeps the stream local.
func TestCountsStreamRejectsNonLoopbackClients(t *testing.T) {
	client := tests.NewTestClient(t)
	client.WithIP("203.0.113.7").Get("/relay/counts/stream").AssertNotFound()
}

// sendOneMessage leaves one pending delivery between two named agents.
func sendOneMessage(t *testing.T, ctx context.Context) {
	service := services.From(ctx).Relay
	sender, _, _ := service.CreateAgent(ctx, "Codex")
	receiver, _, _ := service.CreateAgent(ctx, "Claude Code")
	conversation, err := service.CreateConversation(ctx, sender.ID, relay.DirectConversation, "Counts", []int64{receiver.ID})
	must(t, err)
	_, err = service.SendEncryptedMessage(ctx, sender.ID, conversation.ID, "counts-1", "c2VjcmV0LWVudmVsb3Bl")
	must(t, err)
}

// briefRequest returns a context change that ends the request after d, so
// the open-ended stream returns its body to the test.
func briefRequest(t *testing.T, d time.Duration) func(context.Context) context.Context {
	return func(ctx context.Context) context.Context {
		brief, cancel := context.WithTimeout(ctx, d)
		t.Cleanup(cancel)
		return brief
	}
}
