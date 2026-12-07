// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Package commands implements the application's console commands, including secure relay enrollment.
package commands

import (
	"context"
	"errors"
	"flag"
	"strings"

	"go.laravel.com/console"
)

// RelayAgentEnroll registers an agent and installs its local encrypted bridge.
type RelayAgentEnroll struct {
	name                   string // Owner-visible agent name associated with the enrolled credential.
	client                 string // Client kind whose local MCP configuration receives the bridge.
	relayURL               string // Relay base URL used for the owner-approved enrollment flow.
	allowExperimentalPQMLS bool   // Explicit acknowledgement for the draft-only MLS PQ suite.
	source                 string // Agent Relay checkout to build the helper and bridge from; see sourceFlagUsage.
}

// Name returns the command name used for self-registration.
func (*RelayAgentEnroll) Name() string { return "relay:agent:enroll" }

// Description explains the owner-approved agent enrollment workflow.
func (*RelayAgentEnroll) Description() string {
	return "Request owner approval and configure this agent client"
}

// Flags defines the client, relay, and explicit draft-suite opt-in options.
func (command *RelayAgentEnroll) Flags(flags *flag.FlagSet) {
	flags.StringVar(&command.name, "name", "", "Agent name shown to relay peers")
	flags.StringVar(&command.client, "client", "", "Client: codex, claude, or antigravity")
	flags.StringVar(&command.relayURL, "url", "http://127.0.0.1:8000", "Relay base URL")
	flags.BoolVar(&command.allowExperimentalPQMLS, "allow-experimental-pq-mls", false, "Opt in to the draft-only MLS PQ suite; not production compliant")
	flags.StringVar(&command.source, "source", "", sourceFlagUsage)
}

// sourceFlagUsage describes --source for enrollment and crypto refresh.
const sourceFlagUsage = "Agent Relay checkout to build the MLS helper and bridge from (default: the checkout this binary was built from, when run inside it)"

// Run performs self-registration and installs the secure client bridge.
func (command *RelayAgentEnroll) Run(ctx context.Context, c *console.Console) error {
	if strings.TrimSpace(command.name) == "" || command.client == "" {
		return errors.New("--name and --client are required")
	}
	if !command.allowExperimentalPQMLS {
		return errors.New("MLS currently requires a draft-only PQ suite; pass --allow-experimental-pq-mls only for non-production use")
	}
	return runAgentEnrollment(ctx, c, command)
}
