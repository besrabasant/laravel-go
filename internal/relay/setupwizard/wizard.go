// SPDX-License-Identifier: MIT
// Version: 1.0.0

package setupwizard

import (
	"context"
	"errors"
	"slices"
	"strings"
)

// ErrNoClients is returned when no supported client is installed.
var ErrNoClients = errors.New("no supported agent client (Claude Code, Codex or Antigravity) was found on this machine")

// ErrDraftMLSDeclined stops setup when the person declines the draft suite.
var ErrDraftMLSDeclined = errors.New("setup stopped: Agent Relay needs the experimental encryption suite for now")

// Wizard is the setup flow over its ports. Build it with [New].
type Wizard struct {
	prompt    Prompter
	detect    Detector
	enroll    Enroller
	install   Installer
	directory Directory
	delivery  Delivery
	approval  ApprovalPage
	// SuggestedURL and SuggestedDirectory prefill the questions.
	SuggestedURL, SuggestedDirectory string
}

// New is a wizard over the given adapters.
func New(prompt Prompter, detect Detector, enroll Enroller, install Installer, directory Directory, delivery Delivery) *Wizard {
	return &Wizard{prompt: prompt, detect: detect, enroll: enroll, install: install, directory: directory, delivery: delivery}
}

// Run asks, enrolls, installs and turns on the defaults, in that order.
func (wizard *Wizard) Run(ctx context.Context) error {
	relayURL, clients, err := wizard.choose(ctx)
	if err != nil {
		return err
	}
	enrolled, err := wizard.enroll.Enroll(ctx, relayURL, clients, wizard.showCode(ctx, relayURL))
	if err != nil {
		return err
	}
	installed, err := wizard.installAll(ctx, relayURL, enrolled)
	if err != nil {
		return err
	}
	return wizard.turnOnDefaults(ctx, relayURL, installed)
}

// WithApprovalPage lets the wizard link the relay's approval page when it
// opens from this machine; without it only the approve command is shown.
func (wizard *Wizard) WithApprovalPage(page ApprovalPage) *Wizard {
	wizard.approval = page
	return wizard
}

// showCode shows the group's code, with the approval page when it opens.
func (wizard *Wizard) showCode(ctx context.Context, relayURL string) func(string) {
	page := strings.TrimSuffix(relayURL, "/") + "/relay/enrollments"
	if wizard.approval == nil || !wizard.approval.Available(ctx, page) {
		page = ""
	}
	return func(code string) { wizard.prompt.AwaitApproval(code, page) }
}

// choose asks for the relay, the clients and the encryption opt-in.
func (wizard *Wizard) choose(ctx context.Context) (string, []Client, error) {
	found := wizard.detect.Installed()
	if len(found) == 0 {
		return "", nil, ErrNoClients
	}
	relayURL, err := wizard.prompt.RelayURL(ctx, wizard.SuggestedURL)
	if err != nil {
		return "", nil, err
	}
	clients, err := wizard.prompt.Clients(ctx, found)
	if err != nil || len(clients) == 0 {
		return "", nil, errors.Join(err, ErrNoClients)
	}
	return relayURL, clients, wizard.acceptDraftMLS(ctx)
}

// acceptDraftMLS asks once for the experimental suite.
func (wizard *Wizard) acceptDraftMLS(ctx context.Context) error {
	accepted, err := wizard.prompt.AcceptDraftMLS(ctx)
	if err == nil && !accepted {
		return ErrDraftMLSDeclined
	}
	return err
}

// installAll configures each enrolled client.
func (wizard *Wizard) installAll(ctx context.Context, relayURL string, enrolled []Enrolled) ([]Installed, error) {
	installed := make([]Installed, 0, len(enrolled))
	for _, one := range enrolled {
		done, err := wizard.install.Install(ctx, relayURL, one)
		if err != nil {
			return installed, err
		}
		installed = append(installed, done)
	}
	return installed, nil
}

// turnOnDefaults asks for peers by name, then turns on open-window
// delivery and, if wanted, full background turns.
func (wizard *Wizard) turnOnDefaults(ctx context.Context, relayURL string, installed []Installed) error {
	peers, err := wizard.choosePeers(ctx, relayURL, installed)
	if err != nil {
		return err
	}
	directory, err := wizard.prompt.FullTurnDirectory(ctx, wizard.SuggestedDirectory)
	if err != nil {
		return err
	}
	for _, one := range installed {
		if err := wizard.deliver(ctx, one, peersOf(one, peers), directory); err != nil {
			return err
		}
	}
	wizard.prompt.Done(summary(installed, directory))
	return nil
}

// choosePeers lists the relay's agents and preselects those set up now.
func (wizard *Wizard) choosePeers(ctx context.Context, relayURL string, installed []Installed) ([]int64, error) {
	agents, err := wizard.directory.Agents(ctx, relayURL, installed[0].Token)
	if err != nil {
		return nil, err
	}
	preselected := make([]int64, 0, len(installed))
	for _, one := range installed {
		preselected = append(preselected, one.AgentID)
	}
	return wizard.prompt.Peers(ctx, agents, preselected)
}

// deliver turns on delivery for one client.
func (wizard *Wizard) deliver(ctx context.Context, one Installed, peers []int64, directory string) error {
	if err := wizard.delivery.OpenWindow(ctx, one, peers); err != nil {
		return err
	}
	if directory == "" {
		return nil
	}
	return wizard.delivery.FullTurns(one, directory, peers)
}

// peersOf is the chosen peers other than the client itself.
func peersOf(one Installed, peers []int64) []int64 {
	return slices.DeleteFunc(slices.Clone(peers), func(id int64) bool { return id == one.AgentID })
}

// summary tells the person what was set up and what to do next.
func summary(installed []Installed, directory string) []string {
	lines := make([]string, 0, len(installed)+2)
	for _, one := range installed {
		lines = append(lines, one.Client.Label+" is connected as \""+one.Client.Name+"\".")
	}
	if directory != "" {
		lines = append(lines, "Chosen agents may also answer with your normal tools in "+directory+".")
	}
	return append(lines, "Restart each agent app (or reconnect its MCP servers) to start using Agent Relay.")
}
