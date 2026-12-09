// SPDX-License-Identifier: MIT
// Version: 1.0.0

package setupwizard

import (
	"errors"
	"slices"
	"testing"

	"app/internal/relay"
)

// TestSetupConnectsInstalledClientsToEachOther enrolls both clients under
// one code and makes each the other's peer, never its own.
func TestSetupConnectsInstalledClientsToEachOther(t *testing.T) {
	m := newFakeMachine()
	if err := m.run(); err != nil {
		t.Fatal(err)
	}
	if m.code != "ABCD-EFGH" || len(m.enrolled) != 2 || !slices.Equal(m.preselected, []int64{1, 2}) {
		t.Fatalf("code %q, enrolled %v, preselected %v", m.code, m.enrolled, m.preselected)
	}
	if !slices.Equal(m.openWindow[relay.ClientClaude], []int64{2}) || !slices.Equal(m.openWindow[relay.ClientCodex], []int64{1}) {
		t.Fatalf("peers = %v", m.openWindow)
	}
	if m.saved[relay.ClientCodex][0].Directory != "" {
		t.Fatalf("full turns on by default: %v", m.saved)
	}
}

// TestFullTurnsAndWorkPeersAreSavedInOneWrite saves the folder, the
// background peers and the work peers together, without the app itself.
func TestFullTurnsAndWorkPeersAreSavedInOneWrite(t *testing.T) {
	m := newFakeMachine()
	m.directory = "/home/me/project"
	m.workPeers = []int64{1, 2, 9}
	if err := m.run(); err != nil {
		t.Fatal(err)
	}
	writes := m.saved[relay.ClientCodex]
	want := DeliveryPlan{Directory: "/home/me/project", Peers: []int64{1}, WorkPeers: []int64{1}}
	if len(writes) != 1 || writes[0].Directory != want.Directory || !slices.Equal(writes[0].Peers, want.Peers) || !slices.Equal(writes[0].WorkPeers, want.WorkPeers) {
		t.Fatalf("codex writes = %+v, want one %+v (9 is not a chosen peer)", writes, want)
	}
}

// TestAConnectedAppKeepsItsAgent enrolls only Claude Code; Codex keeps
// agent 7 and still gets its delivery settings.
func TestAConnectedAppKeepsItsAgent(t *testing.T) {
	m := newFakeMachine()
	m.connectCodex(DeliveryPlan{})
	if err := m.run(); err != nil {
		t.Fatal(err)
	}
	if len(m.enrolled) != 1 || m.enrolled[0].Kind != relay.ClientClaude || !slices.Equal(m.preselected, []int64{7, 1}) {
		t.Fatalf("enrolled %v, preselected %v", m.enrolled, m.preselected)
	}
	if !slices.Equal(m.openWindow[relay.ClientCodex], []int64{1}) || len(m.saved[relay.ClientCodex]) != 1 {
		t.Fatalf("codex delivery: window %v, saved %v", m.openWindow, m.saved)
	}
}

// TestNoPairingCodeWhenEveryAppIsConnected skips enrolling altogether.
func TestNoPairingCodeWhenEveryAppIsConnected(t *testing.T) {
	m := newFakeMachine()
	m.connectCodex(DeliveryPlan{})
	m.found = m.found[1:]
	if err := m.run(); err != nil || m.code != "" || m.enrolled != nil {
		t.Fatalf("err %v, code %q, enrolled %v", err, m.code, m.enrolled)
	}
}

// TestReconnectingAnywayEnrollsTheAppAgain enrolls a connected app the
// person picked to reconnect as a new agent.
func TestReconnectingAnywayEnrollsTheAppAgain(t *testing.T) {
	m := newFakeMachine()
	m.connectCodex(DeliveryPlan{})
	m.reconnect = []Client{m.found[1]}
	if err := m.run(); err != nil || len(m.enrolled) != 2 || m.code == "" {
		t.Fatalf("err %v, enrolled %v, code %q", err, m.enrolled, m.code)
	}
}

// TestAConnectedAppKeepsItsDeliveryWhenDefaultsAreAccepted preselects the
// app's current peers, work peers and folder and saves them back as they were.
func TestAConnectedAppKeepsItsDeliveryWhenDefaultsAreAccepted(t *testing.T) {
	m := newFakeMachine()
	current := DeliveryPlan{Directory: "/home/me/project", Peers: []int64{2, 3}, WorkPeers: []int64{1}}
	m.connectCodex(current)
	m.found = m.found[1:]
	if err := m.run(); err != nil {
		t.Fatal(err)
	}
	writes := m.saved[relay.ClientCodex]
	if len(writes) != 1 || writes[0].Directory != current.Directory || !slices.Equal(writes[0].Peers, current.Peers) || !slices.Equal(writes[0].WorkPeers, current.WorkPeers) {
		t.Fatalf("codex writes = %+v, want %+v", writes, current)
	}
	if !slices.Equal(m.openWindow[relay.ClientCodex], current.Peers) {
		t.Fatalf("window peers = %v", m.openWindow[relay.ClientCodex])
	}
}

// TestAnAppThatCouldNotBeCheckedIsLeftAlone skips it with a problem line,
// unless the person ticks it to reconnect as a new agent.
func TestAnAppThatCouldNotBeCheckedIsLeftAlone(t *testing.T) {
	skipped := newFakeMachine()
	skipped.connections.Unchecked = []Unchecked{{Client: skipped.found[1], Reason: "the relay is unreachable"}}
	if err := skipped.run(); err != nil || len(skipped.enrolled) != 1 || len(skipped.saved[relay.ClientCodex]) != 0 {
		t.Fatalf("err %v, enrolled %v, saved %v", err, skipped.enrolled, skipped.saved)
	}
	want := "Codex is set up for this relay but could not be checked: the relay is unreachable. Run agent-relay doctor, then setup again; nothing was changed for it."
	if !slices.Contains(skipped.summary.Problems, want) {
		t.Fatalf("problems = %q", skipped.summary.Problems)
	}
	ticked := newFakeMachine()
	ticked.connections.Unchecked = skipped.connections.Unchecked
	ticked.reconnect = []Client{ticked.found[1]}
	if err := ticked.run(); err != nil || len(ticked.enrolled) != 2 {
		t.Fatalf("ticked: err %v, enrolled %v", err, ticked.enrolled)
	}
}

// TestSetupStopsBeforeEnrolling when nothing is installed or the person
// declines the experimental suite.
func TestSetupStopsBeforeEnrolling(t *testing.T) {
	none := newFakeMachine()
	none.found = nil
	declined := newFakeMachine()
	declined.acceptDraft = false
	if err := none.run(); !errors.Is(err, ErrNoClients) {
		t.Fatalf("no clients: %v", err)
	}
	if err := declined.run(); !errors.Is(err, ErrDraftMLSDeclined) || declined.enrolled != nil {
		t.Fatalf("declined: %v, enrolled %v", err, declined.enrolled)
	}
}

// TestTheApprovalPageIsLinkedOnlyWhenItOpens leaves the link out for a
// relay whose page is not reachable from here.
func TestTheApprovalPageIsLinkedOnlyWhenItOpens(t *testing.T) {
	closed := newFakeMachine()
	open := newFakeMachine()
	open.pageOpens = true
	if closed.run() != nil || closed.approveURL != "" {
		t.Fatalf("closed page linked: %q", closed.approveURL)
	}
	if open.run() != nil || open.approveURL != "http://127.0.0.1:8000/relay/enrollments" {
		t.Fatalf("open page: %q", open.approveURL)
	}
}
