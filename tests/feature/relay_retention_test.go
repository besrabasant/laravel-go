// SPDX-License-Identifier: MIT
// Version: 1.0.0

package feature_test

import (
	"slices"
	"testing"
	"time"

	"app/internal/relay"
	"app/tests"
)

func TestDeliveredPurgeKeepsMessagesStillWaiting(t *testing.T) {
	f := newSessionFixture(t)
	waiting := f.send(t, "waiting", relay.Route{TargetSession: f.windowA.ID})
	read := f.send(t, "read", relay.Route{})
	must(t, f.service.Acknowledge(f.ctx, f.receiver.ID, read.ID))
	deleted, err := f.service.PurgeDeliveredMessagesBefore(f.ctx, time.Now().Add(time.Hour))
	must(t, err)
	if ids := f.inboxIDs(t, f.windowA.ID); deleted != 1 || !slices.Equal(ids, []int64{waiting.ID}) {
		t.Fatalf("deleted = %d, window A inbox = %v; want 1 and [%d]", deleted, ids, waiting.ID)
	}
}

func TestSessionPruneKeepsSessionsSomethingStillNames(t *testing.T) {
	f := newRequestFixture(t)
	f.ask(t, "still-open")
	must(t, f.service.RetireSession(f.ctx, f.receiver.ID, f.windowB.ID))
	result, err := f.service.PruneSessions(f.ctx, time.Hour, time.Now().Add(48*time.Hour))
	must(t, err)
	if result.Sessions != 1 || result.Requests != 0 {
		t.Fatalf("pruned = %+v, want only window B", result)
	}
	if _, err := f.service.SessionInbox(f.ctx, f.receiver.ID, f.windowA.ID, 0); err != nil {
		t.Fatalf("window A was pruned while its question waits: %v", err)
	}
}

func TestSessionPruneRemovesFinishedRequestsAndTheirSessions(t *testing.T) {
	f := newRequestFixture(t)
	question, _ := f.ask(t, "answered")
	f.answerFromA(t, question, "answer-1")
	must(t, f.service.AcknowledgeAsSession(f.ctx, f.receiver.ID, f.windowA.ID, question.ID))
	result, err := f.service.PruneSessions(f.ctx, time.Hour, time.Now().Add(48*time.Hour))
	must(t, err)
	if result.Requests != 1 || result.Sessions == 0 {
		t.Fatalf("pruned = %+v, want the answered request and idle sessions", result)
	}
}

func TestSessionPruneRefusesANonPositiveRetention(t *testing.T) {
	f := newSessionFixture(t)
	if _, err := f.service.PruneSessions(f.ctx, 0, time.Now()); err == nil {
		t.Fatal("a zero retention was accepted")
	}
}

func TestScheduledRetentionCommandsRun(t *testing.T) {
	client := tests.NewTestClient(t)
	client.Command("relay:messages:purge --retention=720h --delivered-only").
		AssertSuccessful().AssertOutputContains("Messages matched: 0.")
	client.Command("relay:sessions:prune --retention=720h").AssertSuccessful()
	client.Command("relay:messages:purge --retention=1h --before=2025-01-01T00:00:00Z").AssertFailed()
}
