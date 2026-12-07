// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import "context"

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

// enableWorkingSessions wires fakes for an enabled bridge with a forking
// provider and returns the forker for scripting.
func (harness *deliveryHarness) enableWorkingSessions(sessions fakeWorkingSessions) *fakeForker {
	forker := &fakeForker{inbox: harness.inbox}
	harness.workingSessions, harness.forker = sessions, forker
	return forker
}
