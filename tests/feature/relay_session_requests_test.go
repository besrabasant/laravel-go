// SPDX-License-Identifier: MIT
// Version: 1.0.0

package feature_test

import (
	"encoding/base64"
	"errors"
	"testing"

	"app/internal/relay"
)

// requestFixture adds the asking (executor) session of the sender.
type requestFixture struct {
	sessionFixture
	executor relay.IssuedSession
}

// newRequestFixture registers the sender's asking session.
func newRequestFixture(t *testing.T) requestFixture {
	f := requestFixture{sessionFixture: newSessionFixture(t)}
	var err error
	f.executor, err = f.service.RegisterSession(f.ctx, f.sender.ID, "codex:thread-1", "orchestrator", "codex")
	must(t, err)
	return f
}

// ask sends a question from the executor session to window A and opens its request.
func (f requestFixture) ask(t *testing.T, correlation string) (relay.Message, relay.SessionRequest) {
	question := f.send(t, "question-"+correlation, relay.Route{SenderSession: f.executor.ID, TargetSession: f.windowA.ID})
	request, err := f.service.OpenSessionRequest(f.ctx, f.sender.ID, f.executor.ID, question.ID, correlation, 0)
	must(t, err)
	return question, request
}

// reply sends a message from one receiver window with a route.
func (f requestFixture) reply(t *testing.T, key string, route relay.Route) relay.Message {
	body := base64.StdEncoding.EncodeToString([]byte("answer " + key))
	message, err := f.service.SendRoutedMessage(f.ctx, f.receiver.ID, f.conversation.ID, key, body, route)
	must(t, err)
	return message
}

// answerFromA answers question from window A and checks the binding.
func (f requestFixture) answerFromA(t *testing.T, question relay.Message, key string) relay.Message {
	answer := f.reply(t, key, relay.Route{SenderSession: f.windowA.ID, TargetSession: f.executor.ID})
	answered, err := f.service.AnswerSessionRequest(f.ctx, f.receiver.ID, f.windowA.ID, question.ID, answer.ID)
	if err != nil || answered.Status != relay.RequestAnswered || *answered.AnswerMessageID != answer.ID {
		t.Fatalf("answered = %+v, %v", answered, err)
	}
	return answer
}

// TestAnswerReturnsToTheAskingSessionBoundToItsRequest runs the whole flow
// and binds exactly one answer.
func TestAnswerReturnsToTheAskingSessionBoundToItsRequest(t *testing.T) {
	f := newRequestFixture(t)
	question, request := f.ask(t, "task-7")
	if request.Status != relay.RequestPending || request.RequesterSessionID != f.windowA.ID || !request.RequesterOnline {
		t.Fatalf("opened request = %+v", request)
	}
	answer := f.answerFromA(t, question, "answer-1")
	other := f.reply(t, "answer-2", relay.Route{SenderSession: f.windowA.ID, TargetSession: f.executor.ID})
	if _, err := f.service.AnswerSessionRequest(f.ctx, f.receiver.ID, f.windowA.ID, question.ID, other.ID); !errors.Is(err, relay.ErrConflict) {
		t.Fatalf("second answer error = %v", err)
	}
	seen, err := f.service.SessionRequestFor(f.ctx, f.sender.ID, f.executor.ID, request.ID, 0)
	if err != nil || *seen.AnswerMessageID != answer.ID {
		t.Fatalf("executor view = %+v, %v", seen, err)
	}
}

// TestOtherSessionsCannotSeeOrAnswerARequest keeps window B and agent-level
// callers out of a request meant for window A.
func TestOtherSessionsCannotSeeOrAnswerARequest(t *testing.T) {
	f := newRequestFixture(t)
	question, request := f.ask(t, "task-8")
	answer := f.reply(t, "answer-b", relay.Route{SenderSession: f.windowB.ID, TargetSession: f.executor.ID})
	if _, err := f.service.AnswerSessionRequest(f.ctx, f.receiver.ID, f.windowB.ID, question.ID, answer.ID); !errors.Is(err, relay.ErrNotFound) {
		t.Fatalf("window B answer error = %v", err)
	}
	for _, session := range []int64{f.windowB.ID, 0} {
		if _, err := f.service.SessionRequestFor(f.ctx, f.receiver.ID, session, request.ID, 0); !errors.Is(err, relay.ErrNotFound) {
			t.Fatalf("session %d read error = %v", session, err)
		}
	}
	f.assertWindowBLockedOut(t, question)
}

// assertWindowBLockedOut checks window B can neither acknowledge the
// question nor list the request.
func (f requestFixture) assertWindowBLockedOut(t *testing.T, question relay.Message) {
	if err := f.service.AcknowledgeAsSession(f.ctx, f.receiver.ID, f.windowB.ID, question.ID); err == nil {
		t.Fatal("window B acknowledged the question")
	}
	listed, err := f.service.SessionRequestsFor(f.ctx, f.windowB.ID, relay.RoleRequester, "")
	if err != nil || len(listed) != 0 {
		t.Fatalf("window B requests = %v, %v", listed, err)
	}
}

// TestRequestsNeedTheAskingSessionAndATargetedQuestion refuses requests
// without a session and untargeted questions; repeating an open is safe.
func TestRequestsNeedTheAskingSessionAndATargetedQuestion(t *testing.T) {
	f := newRequestFixture(t)
	question, _ := f.ask(t, "task-9")
	if _, err := f.service.OpenSessionRequest(f.ctx, f.sender.ID, f.executor.ID, question.ID, "task-9", 0); err != nil {
		t.Fatalf("repeated open error = %v", err)
	}
	untargeted := f.send(t, "untargeted", relay.Route{SenderSession: f.executor.ID})
	if _, err := f.service.OpenSessionRequest(f.ctx, f.sender.ID, f.executor.ID, untargeted.ID, "task-10", 0); !errors.Is(err, relay.ErrInvalid) {
		t.Fatalf("untargeted question error = %v", err)
	}
	if _, err := f.service.OpenSessionRequest(f.ctx, f.sender.ID, 0, question.ID, "task-11", 0); !errors.Is(err, relay.ErrInvalid) {
		t.Fatalf("no session error = %v", err)
	}
}

// TestRequestsRefuseReusedIDsAndMisroutedAnswers refuses a correlation ID
// reused for another question and an answer not sent to the asking session.
func TestRequestsRefuseReusedIDsAndMisroutedAnswers(t *testing.T) {
	f := newRequestFixture(t)
	question, _ := f.ask(t, "task-9")
	second := f.send(t, "question-2", relay.Route{SenderSession: f.executor.ID, TargetSession: f.windowA.ID})
	if _, err := f.service.OpenSessionRequest(f.ctx, f.sender.ID, f.executor.ID, second.ID, "task-9", 0); !errors.Is(err, relay.ErrConflict) {
		t.Fatalf("reused correlation error = %v", err)
	}
	stray := f.reply(t, "stray", relay.Route{SenderSession: f.windowA.ID})
	if _, err := f.service.AnswerSessionRequest(f.ctx, f.receiver.ID, f.windowA.ID, question.ID, stray.ID); !errors.Is(err, relay.ErrInvalid) {
		t.Fatalf("untargeted answer error = %v", err)
	}
}
