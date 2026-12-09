// SPDX-License-Identifier: MIT
// Version: 1.0.0

package feature_test

import (
	"testing"

	"app/internal/relay"
)

// TestAQuestionForTheRequesterReachesOnlyItsSession has window A, which
// received a request from the orchestrator session, ask that session's
// user back: only the orchestrator session sees the question, and the
// receiver's other window does not.
func TestAQuestionForTheRequesterReachesOnlyItsSession(t *testing.T) {
	f := newRequestFixture(t)
	question := f.reply(t, "ask-back", relay.Route{SenderSession: f.windowA.ID, TargetSession: f.executor.ID})
	if _, err := f.service.OpenSessionRequest(f.ctx, f.receiver.ID, f.windowA.ID, question.ID, "ask-back", 0); err != nil {
		t.Fatalf("open request: %v", err)
	}
	if !inboxHas(t, f, f.sender.ID, f.executor.ID, question.ID) {
		t.Fatal("the requesting session did not get the question")
	}
	if inboxHas(t, f, f.receiver.ID, f.windowB.ID, question.ID) {
		t.Fatal("a sibling session saw the question")
	}
}

// inboxHas reports whether a session's inbox holds the message.
func inboxHas(t *testing.T, f requestFixture, agentID, sessionID, messageID int64) bool {
	messages, err := f.service.SessionInbox(f.ctx, agentID, sessionID, 50)
	must(t, err)
	for _, message := range messages {
		if message.ID == messageID {
			return true
		}
	}
	return false
}
