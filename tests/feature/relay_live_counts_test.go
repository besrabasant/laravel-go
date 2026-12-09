// SPDX-License-Identifier: MIT
// Version: 1.0.0

package feature_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"app/internal/relay"
	"app/internal/relay/sqlstore"
)

// activityRecorder is a fake [relay.ActivityObserver] that keeps every notice.
type activityRecorder struct {
	changes []relay.ActivityChange
}

// ActivityChanged records change.
func (r *activityRecorder) ActivityChanged(_ context.Context, change relay.ActivityChange) {
	r.changes = append(r.changes, change)
}

// take returns the notices so far and forgets them.
func (r *activityRecorder) take() []relay.ActivityChange {
	changes := r.changes
	r.changes = nil
	return changes
}

// expectChanges requires exactly want since the last check.
func expectChanges(t *testing.T, recorder *activityRecorder, want ...relay.ActivityChange) {
	t.Helper()
	if got := recorder.take(); !slices.Equal(got, want) {
		t.Fatalf("activity = %v, want %v", got, want)
	}
}

// pendingCounts reads the store's read model at the current time.
func pendingCounts(t *testing.T, ctx context.Context) relay.PendingCounts {
	t.Helper()
	counts, err := sqlstore.NewSQLStore().PendingCounts(ctx, time.Now())
	must(t, err)
	return counts
}

// TestPendingDeliveriesCountOnlyUnacknowledgedReceipts counts one receipt per
// message and recipient until it is acknowledged.
func TestPendingDeliveriesCountOnlyUnacknowledgedReceipts(t *testing.T) {
	f := newSessionFixture(t)
	first := f.send(t, "count-1", relay.Route{})
	f.send(t, "count-2", relay.Route{})
	f.send(t, "count-3", relay.Route{TargetSession: f.windowA.ID})
	if counts := pendingCounts(t, f.ctx); counts.Deliveries != 3 || counts.Requests != 0 || counts.NextExpiry != nil {
		t.Fatalf("counts = %+v, want 3 deliveries", counts)
	}
	must(t, f.service.Acknowledge(f.ctx, f.receiver.ID, first.ID))
	if counts := pendingCounts(t, f.ctx); counts.Deliveries != 2 {
		t.Fatalf("deliveries after acknowledge = %d, want 2", counts.Deliveries)
	}
}

// TestPendingRequestsSkipExpiredAnsweredAndCancelled counts the two live
// requests and reports the earliest expiry among them.
func TestPendingRequestsSkipExpiredAnsweredAndCancelled(t *testing.T) {
	f := newRequestFixture(t)
	f.ask(t, "live-open")
	expiring := f.openExpiring(t, "live-expiring", time.Hour)
	f.openExpiring(t, "live-expired", time.Nanosecond)
	answered, _ := f.ask(t, "live-answered")
	f.answerFromA(t, answered, "live-answer")
	_, cancelled := f.ask(t, "live-cancelled")
	_, err := f.service.CancelSessionRequest(f.ctx, f.sender.ID, f.executor.ID, cancelled.ID)
	must(t, err)
	counts := pendingCounts(t, f.ctx)
	if counts.Requests != 2 || counts.NextExpiry == nil || !counts.NextExpiry.Equal(*expiring.ExpiresAt) {
		t.Fatalf("counts = %+v, want 2 requests expiring at %v", counts, expiring.ExpiresAt)
	}
}

// openExpiring asks window A a question with a time limit.
func (f requestFixture) openExpiring(t *testing.T, correlation string, lifetime time.Duration) relay.SessionRequest {
	question := f.send(t, "question-"+correlation, relay.Route{SenderSession: f.executor.ID, TargetSession: f.windowA.ID})
	request, err := f.service.OpenSessionRequest(f.ctx, f.sender.ID, f.executor.ID, question.ID, correlation, lifetime)
	must(t, err)
	return request
}

// TestServicePublishesActivityOnSendAndAcknowledge checks the notices for a
// send and both acknowledgement paths.
func TestServicePublishesActivityOnSendAndAcknowledge(t *testing.T) {
	f := newRequestFixture(t)
	recorder := &activityRecorder{}
	f.service.UseActivityObserver(recorder)
	plain := f.send(t, "observed-1", relay.Route{})
	expectChanges(t, recorder, relay.ActivityMessageSent)
	must(t, f.service.Acknowledge(f.ctx, f.receiver.ID, plain.ID))
	expectChanges(t, recorder, relay.ActivityMessageAcknowledged)
	targeted := f.send(t, "observed-2", relay.Route{TargetSession: f.windowA.ID})
	must(t, f.service.AcknowledgeAsSession(f.ctx, f.receiver.ID, f.windowA.ID, targeted.ID))
	expectChanges(t, recorder, relay.ActivityMessageSent, relay.ActivityMessageAcknowledged)
}

// TestServicePublishesActivityOnRequestOpenAnswerAndCancel checks the
// notices for each request transition and the messages that carry them.
func TestServicePublishesActivityOnRequestOpenAnswerAndCancel(t *testing.T) {
	f := newRequestFixture(t)
	recorder := &activityRecorder{}
	f.service.UseActivityObserver(recorder)
	question, _ := f.ask(t, "observed-ask")
	expectChanges(t, recorder, relay.ActivityMessageSent, relay.ActivityRequestOpened)
	f.answerFromA(t, question, "observed-answer")
	expectChanges(t, recorder, relay.ActivityMessageSent, relay.ActivityRequestAnswered)
	_, withdrawn := f.ask(t, "observed-cancel")
	_, err := f.service.CancelSessionRequest(f.ctx, f.sender.ID, f.executor.ID, withdrawn.ID)
	must(t, err)
	expectChanges(t, recorder, relay.ActivityMessageSent, relay.ActivityRequestOpened, relay.ActivityRequestCancelled)
}

// TestFailedMutationsPublishNoActivity keeps refused writes silent.
func TestFailedMutationsPublishNoActivity(t *testing.T) {
	f := newRequestFixture(t)
	recorder := &activityRecorder{}
	f.service.UseActivityObserver(recorder)
	if err := f.service.Acknowledge(f.ctx, f.receiver.ID, 999999); err == nil {
		t.Fatal("acknowledged a missing message")
	}
	if _, err := f.service.CancelSessionRequest(f.ctx, f.sender.ID, f.executor.ID, 999999); err == nil {
		t.Fatal("cancelled a missing request")
	}
	expectChanges(t, recorder)
}

// TestRetentionPurgePublishesActivityOnlyWhenItDeletes reports a purge that
// removed messages and stays silent when nothing matched.
func TestRetentionPurgePublishesActivityOnlyWhenItDeletes(t *testing.T) {
	f := newSessionFixture(t)
	f.send(t, "purged-1", relay.Route{})
	recorder := &activityRecorder{}
	f.service.UseActivityObserver(recorder)
	_, err := f.service.PurgeMessagesBefore(f.ctx, time.Now().Add(-time.Hour))
	must(t, err)
	expectChanges(t, recorder)
	deleted, err := f.service.PurgeMessagesBefore(f.ctx, time.Now().Add(time.Hour))
	if err != nil || deleted != 1 {
		t.Fatalf("purged = %d, %v", deleted, err)
	}
	expectChanges(t, recorder, relay.ActivityMessagesPurged)
	if counts := pendingCounts(t, f.ctx); counts.Deliveries != 0 {
		t.Fatalf("deliveries after purge = %d, want 0", counts.Deliveries)
	}
}
