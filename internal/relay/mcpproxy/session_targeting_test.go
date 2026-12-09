// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import "testing"

// TestPlaintextHeaderCarriesTheTargetSession reads back the session label
// and target a sender wrote before the body.
func TestPlaintextHeaderCarriesTheTargetSession(t *testing.T) {
	wrapped := plaintextHeader{session: "orchestrator", target: 7}.wrap("hello")
	header, body := readPlaintextHeader(string(wrapped))
	if header.session != "orchestrator" || header.target != 7 || body != "hello" {
		t.Fatalf("header = %+v, body = %q", header, body)
	}
}

// TestReplyGoesBackToTheSendingSession targets a reply by its reply key.
func TestReplyGoesBackToTheSendingSession(t *testing.T) {
	replyTargets.Remember(501, 9)
	if got := targetFor(encryptedSendInput{IdempotencyKey: "relay-auto-reply-501"}); got != 9 {
		t.Fatalf("target = %d, want 9", got)
	}
	if got := targetFor(encryptedSendInput{IdempotencyKey: "note-1", TargetSessionID: 3}); got != 3 {
		t.Fatalf("explicit target = %d, want 3", got)
	}
}

// TestRelayRoutingMustMatchTheEncryptedTarget refuses a message the relay
// routed to another session than the sender encrypted it for.
func TestRelayRoutingMustMatchTheEncryptedTarget(t *testing.T) {
	if !routedAsEncrypted(map[string]any{"target_session_id": float64(7)}, 7) {
		t.Fatal("matching routing was refused")
	}
	if routedAsEncrypted(map[string]any{}, 7) || routedAsEncrypted(map[string]any{"target_session_id": float64(8)}, 7) {
		t.Fatal("changed routing was accepted")
	}
}

// TestQuestionAndAnswerMarksSurviveEncryption reads back the question's
// correlation ID and the answered question.
func TestQuestionAndAnswerMarksSurviveEncryption(t *testing.T) {
	question := sessionQuestion{ConversationID: 1, RequesterSessionID: 4, CorrelationID: "task-7", Prompt: "Deploy?", Options: []string{"yes", "no"}}
	input := question.sendInput()
	header, body := readPlaintextHeader(string(plaintextHeader{target: input.TargetSessionID, question: input.question}.wrap(input.Body)))
	if header.question != "task-7" || header.target != 4 || body != question.body() {
		t.Fatalf("question header = %+v", header)
	}
	answer := sessionAnswer{ConversationID: 1, QuestionMessageID: 90, Answer: "yes"}.sendInput(3)
	header, body = readPlaintextHeader(string(plaintextHeader{target: 3, answers: answer.answers}.wrap(answer.Body)))
	if header.answers != 90 || header.target != 3 || body != "yes" {
		t.Fatalf("answer header = %+v, body = %q", header, body)
	}
}

// TestOnlyTheBoundAnswerIsTrusted keeps the text of the bound answer only;
// an unbound one is pending and a foreign one refused, both withheld.
func TestOnlyTheBoundAnswerIsTrusted(t *testing.T) {
	for _, tc := range []struct {
		bound int64
		want  string
		body  string
	}{{bound: 5, want: "true", body: "yes"}, {bound: 0, want: "pending", body: ""}, {bound: 6, want: "false", body: ""}} {
		message := map[string]any{"id": float64(5), "body": "yes"}
		markAnswer(message, tc.bound)
		if message[answerVerifiedField] != tc.want || message["body"] != tc.body {
			t.Fatalf("bound %d: %v", tc.bound, message)
		}
	}
}
