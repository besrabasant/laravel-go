// SPDX-License-Identifier: MIT
// Version: 1.0.0

package feature_test

import (
	"errors"
	"testing"
	"time"

	"app/internal/relay"
)

// TestOnlyTheAskingSessionCancelsAndCancelledRequestsTakeNoAnswer withdraws
// a question: window A cannot cancel it, then cannot answer it.
func TestOnlyTheAskingSessionCancelsAndCancelledRequestsTakeNoAnswer(t *testing.T) {
	f := newRequestFixture(t)
	question, request := f.ask(t, "task-12")
	if _, err := f.service.CancelSessionRequest(f.ctx, f.receiver.ID, f.windowA.ID, request.ID); !errors.Is(err, relay.ErrNotFound) {
		t.Fatalf("requester cancel error = %v", err)
	}
	cancelled, err := f.service.CancelSessionRequest(f.ctx, f.sender.ID, f.executor.ID, request.ID)
	if err != nil || cancelled.Status != relay.RequestCancelled {
		t.Fatalf("cancelled = %+v, %v", cancelled, err)
	}
	answer := f.reply(t, "late", relay.Route{SenderSession: f.windowA.ID, TargetSession: f.executor.ID})
	if _, err := f.service.AnswerSessionRequest(f.ctx, f.receiver.ID, f.windowA.ID, question.ID, answer.ID); !errors.Is(err, relay.ErrConflict) {
		t.Fatalf("answer after cancel error = %v", err)
	}
}

// TestExpiredRequestsReportExpiredAndTakeNoAnswer lets a request pass its
// time limit (one nanosecond) and refuses the late answer.
func TestExpiredRequestsReportExpiredAndTakeNoAnswer(t *testing.T) {
	f := newRequestFixture(t)
	question := f.send(t, "question-exp", relay.Route{SenderSession: f.executor.ID, TargetSession: f.windowA.ID})
	request, err := f.service.OpenSessionRequest(f.ctx, f.sender.ID, f.executor.ID, question.ID, "task-13", time.Nanosecond)
	must(t, err)
	if request.Status != relay.RequestExpired {
		t.Fatalf("status = %s, want expired", request.Status)
	}
	answer := f.reply(t, "too-late", relay.Route{SenderSession: f.windowA.ID, TargetSession: f.executor.ID})
	if _, err := f.service.AnswerSessionRequest(f.ctx, f.receiver.ID, f.windowA.ID, question.ID, answer.ID); !errors.Is(err, relay.ErrConflict) {
		t.Fatalf("late answer error = %v", err)
	}
	listed, err := f.service.SessionRequestsFor(f.ctx, f.executor.ID, relay.RoleExecutor, relay.RequestExpired)
	if err != nil || len(listed) != 1 {
		t.Fatalf("expired list = %v, %v", listed, err)
	}
}
