// SPDX-License-Identifier: MIT
// Version: 1.0.0

package feature_test

import (
	"encoding/base64"
	"errors"
	"fmt"
	"testing"

	"app/internal/relay"
)

// extraSession registers another session of the sending agent.
func (f requestFixture) extraSession(t *testing.T, key string) relay.IssuedSession {
	session, err := f.service.RegisterSession(f.ctx, f.sender.ID, key, key, "codex")
	must(t, err)
	return session
}

// askFrom sends a question from session to window A and opens its request.
func (f requestFixture) askFrom(session int64, correlation string) error {
	route := relay.Route{SenderSession: session, TargetSession: f.windowA.ID}
	body := base64.StdEncoding.EncodeToString([]byte("question " + correlation))
	question, err := f.service.SendRoutedMessage(f.ctx, f.sender.ID, f.conversation.ID, "q-"+correlation, body, route)
	if err != nil {
		return err
	}
	_, err = f.service.OpenSessionRequest(f.ctx, f.sender.ID, session, question.ID, correlation, 0)
	return err
}

// TestMoreSessionsDoNotRaiseTheAgentSendBudget refuses a send once all of
// the agent's sessions together sent SendsPerAgentPerHour.
func TestMoreSessionsDoNotRaiseTheAgentSendBudget(t *testing.T) {
	f := newRequestFixture(t)
	second := f.extraSession(t, "codex:thread-2")
	for i := range relay.SendsPerAgentPerHour {
		f.send(t, fmt.Sprintf("m-%d", i), relay.Route{SenderSession: []int64{f.executor.ID, second.ID}[i%2]})
	}
	body := base64.StdEncoding.EncodeToString([]byte("envelope extra"))
	if _, err := f.service.SendRoutedMessage(f.ctx, f.sender.ID, f.conversation.ID, "extra", body, relay.Route{}); !errors.Is(err, relay.ErrRateLimited) {
		t.Fatalf("send over the agent budget: %v", err)
	}
}

// TestMoreSessionsDoNotRaiseTheAgentAskBudget refuses a request once all
// of the agent's sessions together opened AsksPerAgentPerHour.
func TestMoreSessionsDoNotRaiseTheAgentAskBudget(t *testing.T) {
	f := newRequestFixture(t)
	sessions := []int64{f.executor.ID, f.extraSession(t, "codex:thread-2").ID, f.extraSession(t, "codex:thread-3").ID}
	for i := range relay.AsksPerAgentPerHour {
		must(t, f.askFrom(sessions[i%3], fmt.Sprintf("task-%d", i)))
	}
	if err := f.askFrom(sessions[2], "task-extra"); !errors.Is(err, relay.ErrRateLimited) {
		t.Fatalf("ask over the agent budget: %v", err)
	}
}

// TestAnAgentMayRegisterTenNewSessionsAnHour refuses the next new session
// but still lets a known session register again.
func TestAnAgentMayRegisterTenNewSessionsAnHour(t *testing.T) {
	f := newRequestFixture(t)
	sessions, _ := f.service.Sessions(f.ctx, f.sender.ID, f.sender.ID)
	for i := len(sessions); i < relay.NewSessionsPerAgentPerHour; i++ {
		f.extraSession(t, fmt.Sprintf("codex:new-%d", i))
	}
	if _, err := f.service.RegisterSession(f.ctx, f.sender.ID, "codex:one-too-many", "x", "codex"); !errors.Is(err, relay.ErrRateLimited) {
		t.Fatalf("session over the budget: %v", err)
	}
	f.extraSession(t, "codex:thread-1")
}
