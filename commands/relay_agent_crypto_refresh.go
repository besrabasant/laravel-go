// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"errors"
	"flag"
	"fmt"

	"go.laravel.com/console"

	"app/internal/relay"
	"app/internal/relay/enrollclient"
	"app/internal/relay/mcpproxy"
)

// RelayAgentCryptoRefresh republishes the enrolled agent's MLS KeyPackage.
type RelayAgentCryptoRefresh struct {
	client, name, relayURL string
	allowExperimentalPQMLS bool
}

func (*RelayAgentCryptoRefresh) Name() string { return "relay:agent:crypto:refresh" }
func (*RelayAgentCryptoRefresh) Description() string {
	return "Publish a KeyPackage using the experimental draft MLS PQ suite"
}

func (command *RelayAgentCryptoRefresh) Flags(flags *flag.FlagSet) {
	flags.StringVar(&command.client, "client", "", "Enrolled client: codex, claude, or antigravity")
	flags.StringVar(&command.name, "name", "", "Agent name used in its MLS identity")
	flags.StringVar(&command.relayURL, "url", "http://127.0.0.1:8000", "Relay base URL")
	flags.BoolVar(&command.allowExperimentalPQMLS, "allow-experimental-pq-mls", false, "Opt in to the draft-only MLS PQ suite; not production compliant")
}

func (command *RelayAgentCryptoRefresh) Run(ctx context.Context, c *console.Console) error {
	if !command.allowExperimentalPQMLS {
		return errors.New("MLS currently requires a draft-only PQ suite; pass --allow-experimental-pq-mls only for non-production use")
	}
	if command.name == "" {
		return errors.New("--name is required")
	}
	client, err := relay.ParseAgentClient(command.client)
	if err != nil {
		return err
	}
	baseURL, err := enrollmentBaseURL(command.relayURL)
	if err != nil {
		return err
	}
	installationID, err := enrollclient.InstallationIDForClient(client)
	if err != nil {
		return err
	}
	token, err := enrollclient.LoadToken(enrollclient.SystemCredentialStore{}, installationID)
	if err != nil {
		return err
	}
	helperPath, err := installAgentCryptoHelper()
	if err != nil {
		return err
	}
	identity, err := initializeAgentMLS(ctx, helperPath, installationID, string(client)+":"+command.name)
	if err != nil {
		return fmt.Errorf("initialize post-quantum MLS identity: %w", err)
	}
	if err := mcpproxy.ReplaceKeyPackage(ctx, baseURL, token, identity.keyPackage); err != nil {
		return err
	}
	bridgePath, err := installAgentBridge(helperPath)
	if err != nil {
		return fmt.Errorf("install updated secure agent bridge: %w", err)
	}
	if _, err := enrollclient.ConfigureWithStore(client, baseURL, token, bridgePath, installationID, enrollclient.SystemCredentialStore{}, command.allowExperimentalPQMLS); err != nil {
		return fmt.Errorf("update secure agent MCP configuration: %w", err)
	}
	if err := enrollclient.InstallSkill(client); err != nil {
		return fmt.Errorf("update agent inbox instructions: %w", err)
	}
	c.Successf("Published an experimental draft-suite MLS KeyPackage for %s.", client)
	c.Line("Warning: this suite is not standards-final or production-compliant.")
	c.Line("Updated the local bridge and MCP configuration. Reload the MCP server in the running agent session.")
	c.Linef("MLS identity fingerprint: %s", identity.fingerprint)
	return nil
}
