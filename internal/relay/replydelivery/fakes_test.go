// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import (
	"context"
	"errors"
	"time"
)

// fakeInbox lists a fixed pending set and drops a message once the fake
// launcher acknowledges it, mirroring the relay's acknowledge_message tool.
type fakeInbox struct {
	pending []Message
	// beforeListing, when set, runs before each listing, so a test can
	// acknowledge a message the way the user's open session would.
	beforeListing func()
	// failVerification makes every listing after the first fail, as when
	// the relay drops during a turn.
	failVerification bool
	listings         int
}

// PendingMessages returns a copy of the current pending set, or the scripted
// verification failure.
func (inbox *fakeInbox) PendingMessages(context.Context) ([]Message, error) {
	inbox.listings++
	if inbox.beforeListing != nil {
		inbox.beforeListing()
	}
	if inbox.failVerification && inbox.listings > 1 {
		return nil, errors.New("relay inbox unreachable")
	}
	return append([]Message(nil), inbox.pending...), nil
}

// acknowledge removes a message as the relay would after acknowledge_message.
func (inbox *fakeInbox) acknowledge(id MessageID) {
	kept := inbox.pending[:0]
	for _, message := range inbox.pending {
		if message.ID != id {
			kept = append(kept, message)
		}
	}
	inbox.pending = kept
}

// fakeReachability returns a scripted reachability error and counts checks.
type fakeReachability struct {
	err    error
	checks int
}

// CheckReachable records the check and returns the scripted error.
func (reachability *fakeReachability) CheckReachable(context.Context) error {
	reachability.checks++
	return reachability.err
}

// fakeLauncher runs no process; it optionally acknowledges the message and
// independently returns a scripted error, as a provider may do both.
type fakeLauncher struct {
	inbox       *fakeInbox
	acknowledge bool
	err         error
	launches    int
	lastTurn    FreshTurn
}

// LaunchTurn simulates a provider turn's effect on the inbox.
func (launcher *fakeLauncher) LaunchTurn(_ context.Context, turn FreshTurn) error {
	launcher.launches++
	launcher.lastTurn = turn
	if launcher.acknowledge {
		launcher.inbox.acknowledge(turn.Message.ID)
	}
	return launcher.err
}

// fakeState keeps the schedule in memory and counts saves; with failNextSave
// set the next save fails once and stores nothing.
type fakeState struct {
	schedule     DeliverySchedule
	saves        int
	failNextSave bool
}

// LoadSchedule returns the preset schedule.
func (state *fakeState) LoadSchedule() (DeliverySchedule, error) { return state.schedule, nil }

// SaveSchedule stores a copy so later core mutations do not leak into it.
func (state *fakeState) SaveSchedule(schedule DeliverySchedule) error {
	state.saves++
	if state.failNextSave {
		state.failNextSave = false
		return errStateDiskFull
	}
	state.schedule = DeliverySchedule{}
	for id, record := range schedule {
		state.schedule[id] = record
	}
	return nil
}

// fakeJournal collects recorded turns.
type fakeJournal struct{ records []TurnRecord }

// RecordTurn appends the record.
func (journal *fakeJournal) RecordTurn(record TurnRecord) error {
	journal.records = append(journal.records, record)
	return nil
}

// fakeClock returns a settable instant.
type fakeClock struct{ now time.Time }

// Now returns the fake instant.
func (clock *fakeClock) Now() time.Time { return clock.now }

// deliveryHarness wires the core to fakes behind every port.
type deliveryHarness struct {
	inbox        *fakeInbox
	reachability *fakeReachability
	launcher     *fakeLauncher
	state        *fakeState
	journal      *fakeJournal
	clock        *fakeClock
	sessions     *fakeSessionGuard
	// workingSessions and forker stay nil unless a test enables
	// working-session replies.
	workingSessions WorkingSessions
	forker          WorkingSessionForker
	membership      *fakeMembership
	senders         *fakeSenders
	// live stays nil unless a test enables live-session delivery.
	live *LiveDeliveryPorts
	// background, full, locks, and notes are the open-session-first
	// ports; nil keeps them off.
	background BackgroundPolicies
	full       FullAgentLauncher
	locks      ConversationTurnLock
	notes      SessionNotes
}

// allowedPeer is the sender of the harness message and the peer named in
// [registeredWorkingSession].
const allowedPeer PeerID = 12

// newDeliveryHarness returns fakes with one replyable pending message (ID 41)
// from [allowedPeer].
func newDeliveryHarness() *deliveryHarness {
	inbox := &fakeInbox{pending: []Message{{ID: 41, ConversationID: 9, Sender: allowedPeer, Replyable: true}}}
	return &deliveryHarness{
		inbox: inbox, reachability: &fakeReachability{}, launcher: &fakeLauncher{inbox: inbox},
		state: &fakeState{}, journal: &fakeJournal{},
		clock:    &fakeClock{now: time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)},
		sessions: &fakeSessionGuard{},
	}
}

// ports returns the harness fakes as core ports.
func (harness *deliveryHarness) ports() ReplyDeliveryPorts {
	return ReplyDeliveryPorts{
		Inbox: harness.inbox, Reachability: harness.reachability, Launcher: harness.launcher,
		State: harness.state, Journal: harness.journal, Clock: harness.clock,
		Sessions:        harness.sessions,
		WorkingSessions: harness.workingSessions, Forker: harness.forker, Membership: harness.membershipPort(),
		Senders: harness.sendersPort(), Live: harness.live,
		Background: harness.background, FullLauncher: harness.full, ConversationLocks: harness.locks, Notes: harness.notes,
	}
}

// sendersPort returns the fake as a port, or nil when none is wired.
func (harness *deliveryHarness) sendersPort() SenderAuthentication {
	if harness.senders == nil {
		return nil
	}
	return harness.senders
}

// membershipPort returns the fake as a port, or nil when none is wired, so a
// nil fake never becomes a non-nil interface.
func (harness *deliveryHarness) membershipPort() ConversationMembership {
	if harness.membership == nil {
		return nil
	}
	return harness.membership
}
