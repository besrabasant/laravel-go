// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import (
	"context"
	"errors"
)

// fakeWorkingSessions returns a scripted registration or lookup error.
type fakeWorkingSessions struct {
	session WorkingSession
	err     error
}

// CurrentWorkingSession returns the scripted registration.
func (sessions fakeWorkingSessions) CurrentWorkingSession() (WorkingSession, error) {
	return sessions.session, sessions.err
}

// fakeForker records forks and returns a scripted error; like a real fork it
// can acknowledge the message through the shared fake inbox.
type fakeForker struct {
	inbox       *fakeInbox
	acknowledge bool
	err         error
	forks       []ForkedTurn
}

// ForkTurn records the fork and simulates its effect on the inbox.
func (forker *fakeForker) ForkTurn(_ context.Context, turn ForkedTurn) error {
	forker.forks = append(forker.forks, turn)
	if forker.acknowledge {
		forker.inbox.acknowledge(turn.Message.ID)
	}
	return forker.err
}

// registeredWorkingSession is the registration used by enabled-mode tests.
var registeredWorkingSession = WorkingSession{
	ID: "3f1c2a4e-1111-4222-8333-944455556666", Directory: "/work/project", AllowedPeers: PeerAllowlist{allowedPeer},
}

// fakeMembership answers the direct-conversation check from a scripted
// roster verdict or error and records each check.
type fakeMembership struct {
	direct bool
	err    error
	checks []PeerID
}

// IsDirectWith records the checked sender and returns the scripted verdict.
func (membership *fakeMembership) IsDirectWith(_ context.Context, _ ConversationID, peer PeerID) (bool, error) {
	membership.checks = append(membership.checks, peer)
	return membership.direct, membership.err
}

// fakeSenders answers the MLS sender proof with a scripted verdict.
type fakeSenders struct{ proven bool }

// IsAuthenticatedSender returns the scripted verdict.
func (senders *fakeSenders) IsAuthenticatedSender(context.Context, Message) (bool, error) {
	return senders.proven, nil
}

// errRosterUnreadable is a scripted roster lookup failure.
var errRosterUnreadable = errors.New("local MLS group not found")

// enableWorkingSessions wires fakes for an enabled bridge with a forking
// provider and a direct conversation, and returns the forker for scripting.
func (harness *deliveryHarness) enableWorkingSessions(sessions fakeWorkingSessions) *fakeForker {
	forker := &fakeForker{inbox: harness.inbox}
	harness.workingSessions, harness.forker = sessions, forker
	harness.membership = &fakeMembership{direct: true}
	harness.senders = &fakeSenders{proven: true}
	return forker
}
