package commands

import (
	"context"
	"errors"
	"flag"

	"go.laravel.com/console"

	"app/internal/relay/enrollclient"
	"app/internal/relay/mcpproxy"
)

type RelayAgentProxy struct {
	relayURL, installationID string
}

func (*RelayAgentProxy) Name() string { return "relay:agent:proxy" }
func (*RelayAgentProxy) Description() string {
	return "Run the local credential-backed Agent Relay MCP bridge"
}
func (command *RelayAgentProxy) Flags(flags *flag.FlagSet) {
	flags.StringVar(&command.relayURL, "url", "", "Relay base URL")
	flags.StringVar(&command.installationID, "installation-id", "", "OS credential-store account identifier")
}

func (command *RelayAgentProxy) Run(ctx context.Context, _ *console.Console) error {
	if command.relayURL == "" || command.installationID == "" {
		return errors.New("--url and --installation-id are required")
	}
	token, err := enrollclient.LoadToken(enrollclient.SystemCredentialStore{}, command.installationID)
	if err != nil {
		return err
	}
	return mcpproxy.Run(ctx, command.relayURL, token)
}
