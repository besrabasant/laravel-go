package commands

import (
	"context"
	"errors"
	"flag"

	"go.laravel.com/console"

	"app/internal/relay"
	"app/internal/relay/enrollclient"
	"app/internal/relay/mcpproxy"
)

type RelayAgentProxy struct {
	relayURL, installationID, client string
}

func (*RelayAgentProxy) Name() string { return "relay:agent:proxy" }
func (*RelayAgentProxy) Description() string {
	return "Run the local credential-backed Agent Relay MCP bridge"
}
func (command *RelayAgentProxy) Flags(flags *flag.FlagSet) {
	flags.StringVar(&command.relayURL, "url", "", "Relay base URL")
	flags.StringVar(&command.installationID, "installation-id", "", "OS credential-store account identifier")
	flags.StringVar(&command.client, "client", "", "Agent client: codex, claude, or antigravity")
}

func (command *RelayAgentProxy) Run(ctx context.Context, _ *console.Console) error {
	if command.relayURL == "" || command.installationID == "" {
		return errors.New("--url and --installation-id are required")
	}
	var client relay.AgentClient
	if command.client == "" {
		var err error
		client, err = enrollclient.ClientForInstallationID(command.installationID)
		if err != nil {
			return err
		}
	} else {
		var err error
		client, err = relay.ParseAgentClient(command.client)
		if err != nil {
			return err
		}
	}
	token, err := enrollclient.LoadToken(enrollclient.SystemCredentialStore{}, command.installationID)
	if err != nil {
		return err
	}
	helperPath, err := installAgentCryptoHelper()
	if err != nil {
		return err
	}
	databasePath, err := enrollclient.MLSDatabasePath(command.installationID)
	if err != nil {
		return err
	}
	return mcpproxy.RunSecure(ctx, command.relayURL, token, client, mcpproxy.CryptoHelper{
		Path:           helperPath,
		InstallationID: command.installationID,
		DatabasePath:   databasePath,
	})
}
