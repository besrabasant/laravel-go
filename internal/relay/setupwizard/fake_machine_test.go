// SPDX-License-Identifier: MIT
// Version: 1.0.0

package setupwizard

import (
	"context"

	"app/internal/relay"
)

// fakeMachine stands behind every port and records what the wizard did.
type fakeMachine struct {
	found       []Client
	connections Found
	reconnect   []Client
	acceptDraft bool
	directory   string
	workPeers   []int64
	code        string
	approveURL  string
	pageOpens   bool
	enrolled    []Client
	openWindow  map[relay.AgentClient][]int64
	saved       map[relay.AgentClient][]DeliveryPlan
	preselected []int64
	summary     Summary
}

// newFakeMachine has Claude Code and Codex installed, neither connected.
func newFakeMachine() *fakeMachine {
	return &fakeMachine{
		found:       []Client{{Kind: relay.ClientClaude, Label: "Claude Code", Name: "Claude Code"}, {Kind: relay.ClientCodex, Label: "Codex", Name: "Codex"}},
		acceptDraft: true, openWindow: map[relay.AgentClient][]int64{}, saved: map[relay.AgentClient][]DeliveryPlan{},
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

// Reconnect picks the configured clients.
func (m *fakeMachine) Reconnect(context.Context, Found) ([]Client, error) {
	return m.reconnect, nil
}

// AwaitApproval records the code and page shown.
func (m *fakeMachine) AwaitApproval(code, approveURL string) { m.code, m.approveURL = code, approveURL }

// Available answers as configured.
func (m *fakeMachine) Available(context.Context, string) bool { return m.pageOpens }

// Peers picks the preselected agents.
func (m *fakeMachine) Peers(_ context.Context, _ []Agent, preselected []int64) ([]int64, error) {
	m.preselected = preselected
	return preselected, nil
}

// WorkPeers answers as configured, or accepts the preselection.
func (m *fakeMachine) WorkPeers(_ context.Context, _ []Agent, preselected []int64) ([]int64, error) {
	if m.workPeers != nil {
		return m.workPeers, nil
	}
	return preselected, nil
}

// FullTurnDirectory answers as configured, or accepts the default.
func (m *fakeMachine) FullTurnDirectory(_ context.Context, suggested string, on bool) (string, error) {
	if m.directory != "" || !on {
		return m.directory, nil
	}
	return suggested, nil
}

// Done records the summary.
func (m *fakeMachine) Done(summary Summary) { m.summary = summary }

// Installed returns the found clients.
func (m *fakeMachine) Installed() []Client { return m.found }

// Connected returns the configured connections.
func (m *fakeMachine) Connected(context.Context, string, []Client) (Found, error) {
	return m.connections, nil
}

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

// Agents lists the two new agents, a connected one and two others.
func (m *fakeMachine) Agents(context.Context, string, string) ([]Agent, error) {
	return []Agent{{ID: 1, Name: "Claude Code"}, {ID: 2, Name: "Codex"}, {ID: 3, Name: "Helper"}, {ID: 7, Name: "Codex old"}, {ID: 9, Name: "Someone else"}}, nil
}

// OpenWindow records the peers.
func (m *fakeMachine) OpenWindow(_ context.Context, installed Installed, peers []int64) error {
	m.openWindow[installed.Client.Kind] = peers
	return nil
}

// Save records every write.
func (m *fakeMachine) Save(installed Installed, plan DeliveryPlan) error {
	m.saved[installed.Client.Kind] = append(m.saved[installed.Client.Kind], plan)
	return nil
}

// Check finds nothing wrong.
func (m *fakeMachine) Check(context.Context, Installed) Health { return Health{} }

// run runs a wizard over the machine.
func (m *fakeMachine) run() error {
	ports := Ports{Prompter: m, Detector: m, Connections: m, Enroller: m, Installer: m, Directory: m, Delivery: m, Checkup: m}
	wizard := New(ports).WithApprovalPage(m)
	wizard.SuggestedURL = "http://127.0.0.1:8000"
	return wizard.Run(context.Background())
}

// connectCodex marks Codex as already connected as agent 7, with the
// given current delivery.
func (m *fakeMachine) connectCodex(current DeliveryPlan) {
	codex := Installed{Enrolled: Enrolled{Client: m.found[1], AgentID: 7, Token: "kept"}, InstallationID: "codex-id"}
	m.connections.Connected = []Connection{{Installed: codex, Current: current}}
}
