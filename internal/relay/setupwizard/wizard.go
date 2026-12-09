// SPDX-License-Identifier: MIT
// Version: 1.0.0

package setupwizard

import (
	"context"
	"errors"
	"strings"
)

// ErrNoClients is returned when no supported client is installed.
var ErrNoClients = errors.New("no supported agent client (Claude Code, Codex or Antigravity) was found on this machine")

// ErrDraftMLSDeclined stops setup when the person declines the draft suite.
var ErrDraftMLSDeclined = errors.New("setup stopped: Agent Relay needs the experimental encryption suite for now")

// Wizard is the setup flow over its ports. Build it with [New].
type Wizard struct {
	prompt      Prompter
	detect      Detector
	connections Connections
	enroll      Enroller
	install     Installer
	directory   Directory
	delivery    Delivery
	checkup     Checkup
	approval    ApprovalPage
	// SuggestedURL and SuggestedDirectory prefill the questions.
	SuggestedURL, SuggestedDirectory string
}

// New is a wizard over the given adapters.
func New(ports Ports) *Wizard {
	return &Wizard{prompt: ports.Prompter, detect: ports.Detector, connections: ports.Connections, enroll: ports.Enroller,
		install: ports.Installer, directory: ports.Directory, delivery: ports.Delivery, checkup: ports.Checkup}
}

// Run asks, connects the apps that are not connected yet, turns on the
// defaults for every chosen app and checks each one, in that order.
func (wizard *Wizard) Run(ctx context.Context) error {
	relayURL, clients, err := wizard.choose(ctx)
	if err != nil {
		return err
	}
	configured, err := wizard.connect(ctx, relayURL, clients)
	if err != nil {
		return err
	}
	return wizard.turnOnDefaults(ctx, relayURL, configured)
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
