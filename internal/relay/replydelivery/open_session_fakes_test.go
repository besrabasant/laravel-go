// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import (
	"context"
	"errors"
)

// fakeBackgroundPolicies returns a scripted policy or error.
type fakeBackgroundPolicies struct {
	policy BackgroundPolicy
	err    error
}

// CurrentBackgroundPolicy returns the scripted answer.
func (policies fakeBackgroundPolicies) CurrentBackgroundPolicy() (BackgroundPolicy, error) {
	return policies.policy, policies.err
}

// fullPolicy is full mode for allowedPeer in /work/project.
var fullPolicy = BackgroundPolicy{Mode: BackgroundModeFull, Directory: "/work/project", FullPeers: PeerAllowlist{allowedPeer}}

// fakeFullLauncher records full turns, optionally acknowledges them, and
// returns a scripted error.
type fakeFullLauncher struct {
	inbox       *fakeInbox
	acknowledge bool
	err         error
	turns       []FullTurn
}

// LaunchFullTurn records the turn and applies the script.
func (launcher *fakeFullLauncher) LaunchFullTurn(_ context.Context, turn FullTurn) error {
	launcher.turns = append(launcher.turns, turn)
	if launcher.acknowledge {
		launcher.inbox.acknowledge(turn.Message.ID)
	}
	return launcher.err
}

// enableFull wires full mode with a proven sender in a direct conversation
// and returns the full launcher for scripting.
func (harness *deliveryHarness) enableFull() *fakeFullLauncher {
	launcher := &fakeFullLauncher{inbox: harness.inbox, acknowledge: true}
	harness.background, harness.full = fakeBackgroundPolicies{policy: fullPolicy}, launcher
	harness.membership = &fakeMembership{direct: true}
	harness.senders = &fakeSenders{proven: true}
	return launcher
}

// fakeConversationLocks scripts whether the lock is held and counts releases.
type fakeConversationLocks struct {
	held     bool
	err      error
	releases int
}

// TryLockConversation returns the scripted state.
func (locks *fakeConversationLocks) TryLockConversation(ConversationID) (ConversationLease, bool, error) {
	if locks.err != nil || locks.held {
		return nil, false, locks.err
	}
	return fakeLease{locks: locks}, true, nil
}

// fakeLease counts its release on the owning fake.
type fakeLease struct{ locks *fakeConversationLocks }

// Release counts the release.
func (lease fakeLease) Release() error {
	lease.locks.releases++
	return nil
}

// errLockUnusable is a scripted lock failure.
var errLockUnusable = errors.New("lock file unusable")

// fakeSessionNotes records the notes it is given.
type fakeSessionNotes struct{ notes []SessionNote }

// AddNote records the note.
func (notes *fakeSessionNotes) AddNote(_ context.Context, note SessionNote) error {
	notes.notes = append(notes.notes, note)
	return nil
}
