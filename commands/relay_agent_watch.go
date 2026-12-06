// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"flag"

	"go.laravel.com/console"

	"app/internal/relay/mcpproxy"
)

// RelayAgentWatch runs the host-side inbox worker as a long-lived service process.
type RelayAgentWatch struct {
	relayURL               string // Relay origin used by the local watcher.
	installationID         string // Credential-store key for the enrolled agent token.
	client                 string // Provider CLI selected for autonomous turns.
	allowExperimentalPQMLS bool   // Explicit acknowledgement of the draft-only MLS suite.
}

// Name identifies the standalone autonomous relay watcher command.
func (*RelayAgentWatch) Name() string { return "relay:agent:watch" }

// Description explains that this command should run under an OS service manager.
func (*RelayAgentWatch) Description() string {
	return "Run the autonomous Agent Relay inbox watcher as a service"
}

// Flags declares the enrolled installation and relay options for the watcher.
func (command *RelayAgentWatch) Flags(flags *flag.FlagSet) {
	flags.StringVar(&command.relayURL, "url", "", "Relay base URL")
	flags.StringVar(&command.installationID, "installation-id", "", "OS credential-store account identifier")
	flags.StringVar(&command.client, "client", "", "Agent client: codex, claude, or antigravity")
	flags.BoolVar(&command.allowExperimentalPQMLS, "allow-experimental-pq-mls", false, "Enable the draft-only MLS PQ suite; not for production compliance")
}

// Run loads the protected token and keeps one secure watcher active until cancellation.
func (command *RelayAgentWatch) Run(ctx context.Context, _ *console.Console) error {
	proxy := command.proxyConfiguration()
	if err := proxy.validate(); err != nil {
		return err
	}
	client, token, crypto, err := proxy.bridgeConfiguration()
	if err != nil {
		return err
	}
	return mcpproxy.RunAutonomousService(ctx, proxy.relayURL, token, client, crypto)
}

// proxyConfiguration reuses the MCP bridge's validation and credential mapping.
func (command *RelayAgentWatch) proxyConfiguration() *RelayAgentProxy {
	return &RelayAgentProxy{
		relayURL: command.relayURL, installationID: command.installationID,
		client: command.client, allowExperimentalPQMLS: command.allowExperimentalPQMLS,
	}
}
