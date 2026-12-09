// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"errors"
	"flag"
	"os"

	"go.laravel.com/console"

	"app/internal/relay/mcpproxy"
	"app/internal/relay/setupwizard"
)

// errSetupNeedsPerson refuses setup without a person at a terminal, so an
// agent cannot run it to change who may message it.
var errSetupNeedsPerson = errors.New("run agent-relay setup yourself in a terminal; it asks questions only you should answer, so agents must not run it")

// AgentRelaySetup is `agent-relay setup`: it connects the agent apps on
// this machine to a relay with one pairing code and sensible defaults.
type AgentRelaySetup struct {
	relayURL string
	source   string
}

// Name is the command name.
func (*AgentRelaySetup) Name() string { return "setup" }

// Description is shown in the command list.
func (*AgentRelaySetup) Description() string {
	return "Connect the agent apps on this machine to Agent Relay (guided)"
}

// Flags binds the relay address suggestion and the source checkout.
func (command *AgentRelaySetup) Flags(flags *flag.FlagSet) {
	flags.StringVar(&command.relayURL, "url", "http://127.0.0.1:8000", "Relay address suggested by the first question")
	flags.StringVar(&command.source, "source", "", sourceFlagUsage)
}

// Run checks for a person at the terminal and runs the wizard.
func (command *AgentRelaySetup) Run(ctx context.Context, c *console.Console) error {
	if !interactiveTerminal(c) || mcpproxy.InBackgroundRun() {
		return errSetupNeedsPerson
	}
	return command.wizard(c).Run(ctx)
}

// wizard wires the core to this machine's adapters.
func (command *AgentRelaySetup) wizard(c *console.Console) *setupwizard.Wizard {
	installer := &localInstaller{c: c, source: command.source}
	wizard := setupwizard.New(setupwizard.Ports{
		Prompter: terminalPrompter{c: c}, Detector: pathDetector{}, Connections: localConnections{}, Enroller: httpGroupEnroller{},
		Installer: installer, Directory: relayDirectory{}, Delivery: localDelivery{installer: installer}, Checkup: doctorCheckup{},
	})
	wizard.WithApprovalPage(httpApprovalPage{})
	wizard.SuggestedURL = command.relayURL
	wizard.SuggestedDirectory, _ = os.Getwd()
	return wizard
}
