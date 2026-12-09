// SPDX-License-Identifier: MIT
// Version: 1.0.0

package setupwizard

import (
	"context"
	"errors"
	"slices"
	"testing"

	"app/internal/relay"
)

// fakeMachine stands behind every port and records what the wizard did.
type fakeMachine struct {
	found       []Client
	acceptDraft bool
	directory   string
	code        string
	approveURL  string
	pageOpens   bool
	enrolled    []Client
	openWindow  map[relay.AgentClient][]int64
	fullTurns   map[relay.AgentClient]string
	preselected []int64
}

// newFakeMachine has Claude Code and Codex installed.
func newFakeMachine() *fakeMachine {
	return &fakeMachine{
		found:       []Client{{Kind: relay.ClientClaude, Label: "Claude Code", Name: "Claude Code"}, {Kind: relay.ClientCodex, Label: "Codex", Name: "Codex"}},
		acceptDraft: true, openWindow: map[relay.AgentClient][]int64{}, fullTurns: map[relay.AgentClient]string{},
	}
}

// RelayURL keeps the suggestion.
func (m *fakeMachine) RelayURL(_ context.Context, suggested string) (string, error) {
	return suggested, nil
}

// Clients picks every found client.
func (m *fakeMachine) Clients(_ context.Context, found []Client) ([]Client, error) { return found, nil }

// AcceptDraftMLS answers as configured.
func (m *fakeMachine) AcceptDraftMLS(context.Context) (bool, error) { return m.acceptDraft, nil }

// AwaitApproval records the code and page shown.
func (m *fakeMachine) AwaitApproval(code, approveURL string) { m.code, m.approveURL = code, approveURL }

// Available answers as configured.
func (m *fakeMachine) Available(context.Context, string) bool { return m.pageOpens }

// Peers picks the preselected agents.
func (m *fakeMachine) Peers(_ context.Context, _ []Agent, preselected []int64) ([]int64, error) {
	m.preselected = preselected
	return preselected, nil
}

// FullTurnDirectory answers as configured.
func (m *fakeMachine) FullTurnDirectory(context.Context, string) (string, error) {
	return m.directory, nil
}

// Done ignores the summary.
func (m *fakeMachine) Done([]string) {}

// Installed returns the found clients.
func (m *fakeMachine) Installed() []Client { return m.found }

// Enroll approves every client, agent IDs from 1, under code ABCD-EFGH.
func (m *fakeMachine) Enroll(_ context.Context, _ string, clients []Client, show func(string)) ([]Enrolled, error) {
	show("ABCD-EFGH")
	m.enrolled = clients
	enrolled := make([]Enrolled, len(clients))
	for i, client := range clients {
		enrolled[i] = Enrolled{Client: client, AgentID: int64(i + 1), Token: "token"}
	}
	return enrolled, nil
}

// Install configures the client under its kind.
func (m *fakeMachine) Install(_ context.Context, _ string, enrolled Enrolled) (Installed, error) {
	return Installed{Enrolled: enrolled, InstallationID: string(enrolled.Client.Kind)}, nil
}

// Agents lists the two new agents and one other.
func (m *fakeMachine) Agents(context.Context, string, string) ([]Agent, error) {
	return []Agent{{ID: 1, Name: "Claude Code"}, {ID: 2, Name: "Codex"}, {ID: 9, Name: "Someone else"}}, nil
}

// OpenWindow records the peers.
func (m *fakeMachine) OpenWindow(_ context.Context, installed Installed, peers []int64) error {
	m.openWindow[installed.Client.Kind] = peers
	return nil
}

// FullTurns records the directory.
func (m *fakeMachine) FullTurns(installed Installed, directory string, _ []int64) error {
	m.fullTurns[installed.Client.Kind] = directory
	return nil
}

// run runs a wizard over the machine.
func (m *fakeMachine) run() error {
	wizard := New(m, m, m, m, m, m).WithApprovalPage(m)
	wizard.SuggestedURL = "http://127.0.0.1:8000"
	return wizard.Run(context.Background())
}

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
	if len(m.fullTurns) != 0 {
		t.Fatalf("full turns on by default: %v", m.fullTurns)
	}
}

// TestFullTurnsOnlyWhenADirectoryIsChosen turns them on for each client.
func TestFullTurnsOnlyWhenADirectoryIsChosen(t *testing.T) {
	m := newFakeMachine()
	m.directory = "/home/me/project"
	if err := m.run(); err != nil || m.fullTurns[relay.ClientCodex] != "/home/me/project" {
		t.Fatalf("err %v, full turns %v", err, m.fullTurns)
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
