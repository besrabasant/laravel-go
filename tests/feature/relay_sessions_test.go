// SPDX-License-Identifier: MIT
// Version: 1.0.0

package feature_test

import (
	"context"
	"encoding/base64"
	"errors"
	"testing"

	"app/internal/relay"
	"app/services"
	"app/tests"
)

// sessionFixture is a sender and a receiver with two sessions (two windows
// sharing one agent identity) in one direct conversation.
type sessionFixture struct {
	ctx          context.Context
	service      *relay.Service
	sender       relay.Agent
	receiver     relay.Agent
	conversation relay.Conversation
	windowA      relay.IssuedSession
	windowB      relay.IssuedSession
}

// newSessionFixture builds the fixture on a fresh database.
func newSessionFixture(t *testing.T) sessionFixture {
	client := tests.NewTestClient(t)
	f := sessionFixture{ctx: client.Context(), service: services.From(client.Context()).Relay}
	f.sender, _, _ = f.service.CreateAgent(f.ctx, "Codex")
	f.receiver, _, _ = f.service.CreateAgent(f.ctx, "Claude Code")
	var err error
	f.conversation, err = f.service.CreateConversation(f.ctx, f.sender.ID, relay.DirectConversation, "", []int64{f.receiver.ID})
	must(t, err)
	f.windowA, err = f.service.RegisterSession(f.ctx, f.receiver.ID, "claude-session-a", "orchestrator", "claude")
	must(t, err)
	f.windowB, err = f.service.RegisterSession(f.ctx, f.receiver.ID, "claude-session-b", "docs", "claude")
	must(t, err)
	return f
}

// send sends one routed message from the sender.
func (f sessionFixture) send(t *testing.T, key string, route relay.Route) relay.Message {
	body := base64.StdEncoding.EncodeToString([]byte("envelope " + key))
	message, err := f.service.SendRoutedMessage(f.ctx, f.sender.ID, f.conversation.ID, key, body, route)
	must(t, err)
	return message
}

// inboxIDs lists the message IDs a reader sees; session 0 reads agent-level.
func (f sessionFixture) inboxIDs(t *testing.T, session int64) []int64 {
	var messages []relay.Message
	var err error
	if session == 0 {
		messages, err = f.service.Inbox(f.ctx, f.receiver.ID, 0)
	} else {
		messages, err = f.service.SessionInbox(f.ctx, f.receiver.ID, session, 0)
	}
	must(t, err)
	ids := make([]int64, len(messages))
	for index, message := range messages {
		ids[index] = message.ID
	}
	return ids
}

// must fails the test on an error.
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// TestTargetedMessageIsVisibleOnlyToItsSession lists a targeted message
// only for its session: not for the agent's other session, and not for an
// agent-level (old bridge or background) reader.
func TestTargetedMessageIsVisibleOnlyToItsSession(t *testing.T) {
	f := newSessionFixture(t)
	targeted := f.send(t, "to-a", relay.Route{TargetSession: f.windowA.ID})
	shared := f.send(t, "to-agent", relay.Route{})
	if got := f.inboxIDs(t, f.windowA.ID); len(got) != 2 {
		t.Fatalf("window A sees %v, want both messages", got)
	}
	if got := f.inboxIDs(t, f.windowB.ID); len(got) != 1 || got[0] != shared.ID {
		t.Fatalf("window B sees %v, want only the shared message", got)
	}
	if got := f.inboxIDs(t, 0); len(got) != 1 || got[0] != shared.ID {
		t.Fatalf("agent-level reader sees %v, want only the shared message", got)
	}
	_ = targeted
}

// TestOnlyTheTargetSessionCanAcknowledge refuses the other session and an
// agent-level acknowledgement, and keeps the message pending for its target.
func TestOnlyTheTargetSessionCanAcknowledge(t *testing.T) {
	f := newSessionFixture(t)
	targeted := f.send(t, "to-a", relay.Route{TargetSession: f.windowA.ID})
	if err := f.service.AcknowledgeAsSession(f.ctx, f.receiver.ID, f.windowB.ID, targeted.ID); !errors.Is(err, relay.ErrForbidden) {
		t.Fatalf("window B acknowledgement error = %v, want forbidden", err)
	}
	if err := f.service.Acknowledge(f.ctx, f.receiver.ID, targeted.ID); !errors.Is(err, relay.ErrForbidden) {
		t.Fatalf("agent-level acknowledgement error = %v, want forbidden", err)
	}
	if got := f.inboxIDs(t, f.windowA.ID); len(got) != 1 {
		t.Fatalf("message no longer pending for window A: %v", got)
	}
	must(t, f.service.AcknowledgeAsSession(f.ctx, f.receiver.ID, f.windowA.ID, targeted.ID))
	must(t, f.service.AcknowledgeAsSession(f.ctx, f.receiver.ID, f.windowA.ID, targeted.ID))
}

// TestSessionAuthenticationAndTargetChecks accepts only the session's own
// secret for its own agent, and refuses targets outside the conversation.
func TestSessionAuthenticationAndTargetChecks(t *testing.T) {
	f := newSessionFixture(t)
	must(t, f.service.AuthenticateSession(f.ctx, f.receiver.ID, f.windowA.ID, f.windowA.Secret))
	if err := f.service.AuthenticateSession(f.ctx, f.receiver.ID, f.windowA.ID, f.windowB.Secret); !errors.Is(err, relay.ErrForbidden) {
		t.Fatalf("other session's secret error = %v, want forbidden", err)
	}
	if err := f.service.AuthenticateSession(f.ctx, f.sender.ID, f.windowA.ID, f.windowA.Secret); !errors.Is(err, relay.ErrForbidden) {
		t.Fatalf("other agent error = %v, want forbidden", err)
	}
	rotated, err := f.service.RegisterSession(f.ctx, f.receiver.ID, "claude-session-a", "orchestrator", "claude")
	if err != nil || rotated.ID != f.windowA.ID {
		t.Fatalf("re-registration = (%d, %v), want the same session %d", rotated.ID, err, f.windowA.ID)
	}
	if err := f.service.AuthenticateSession(f.ctx, f.receiver.ID, f.windowA.ID, f.windowA.Secret); !errors.Is(err, relay.ErrForbidden) {
		t.Fatalf("rotated-out secret error = %v, want forbidden", err)
	}
}

// TestOnlyARecipientSessionCanBeTargeted refuses the sender's own session
// as a target.
func TestOnlyARecipientSessionCanBeTargeted(t *testing.T) {
	f := newSessionFixture(t)
	own, _ := f.service.RegisterSession(f.ctx, f.sender.ID, "codex-thread", "", "codex")
	body := base64.StdEncoding.EncodeToString([]byte("x"))
	if _, err := f.service.SendRoutedMessage(f.ctx, f.sender.ID, f.conversation.ID, "bad", body, relay.Route{TargetSession: own.ID}); !errors.Is(err, relay.ErrInvalid) {
		t.Fatalf("target outside the recipients error = %v, want invalid", err)
	}
}

// TestSessionListingNeedsASharedConversation lets a conversation peer list
// an agent's sessions and refuses a stranger.
func TestSessionListingNeedsASharedConversation(t *testing.T) {
	f := newSessionFixture(t)
	sessions, err := f.service.Sessions(f.ctx, f.sender.ID, f.receiver.ID)
	if err != nil || len(sessions) != 2 || !sessions[0].Online {
		t.Fatalf("Sessions() = (%+v, %v), want two online sessions", sessions, err)
	}
	stranger, _, _ := f.service.CreateAgent(f.ctx, "Antigravity")
	if _, err := f.service.Sessions(f.ctx, stranger.ID, f.receiver.ID); !errors.Is(err, relay.ErrForbidden) {
		t.Fatalf("stranger error = %v, want forbidden", err)
	}
}

// TestRetiredSessionCanNoLongerBeTargetedUntilItRegistersAgain retires
// window A: new messages may not target it until it registers again, and
// another agent cannot retire it.
func TestRetiredSessionCanNoLongerBeTargetedUntilItRegistersAgain(t *testing.T) {
	f := newSessionFixture(t)
	if err := f.service.RetireSession(f.ctx, f.sender.ID, f.windowA.ID); !errors.Is(err, relay.ErrNotFound) {
		t.Fatalf("foreign retire error = %v", err)
	}
	must(t, f.service.RetireSession(f.ctx, f.receiver.ID, f.windowA.ID))
	body := base64.StdEncoding.EncodeToString([]byte("after retire"))
	if _, err := f.service.SendRoutedMessage(f.ctx, f.sender.ID, f.conversation.ID, "after-retire", body, relay.Route{TargetSession: f.windowA.ID}); !errors.Is(err, relay.ErrInvalid) {
		t.Fatalf("target retired session error = %v", err)
	}
	again, err := f.service.RegisterSession(f.ctx, f.receiver.ID, "claude-session-a", "orchestrator", "claude")
	if err != nil || again.ID != f.windowA.ID {
		t.Fatalf("registered again = %+v, %v", again, err)
	}
	f.send(t, "after-return", relay.Route{TargetSession: f.windowA.ID})
}
