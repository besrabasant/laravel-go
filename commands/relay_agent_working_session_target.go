// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"errors"
	"flag"
	"fmt"

	"app/internal/relay"
	"app/internal/relay/enrollclient"
	"app/internal/relay/mcpproxy"
)

// workingSessionTarget is the enrolled installation whose working-session
// registration a relay:agent:working-session command reads or changes. The
// client is always the one enrolled for that installation, never an input.
type workingSessionTarget struct {
	installationID string // Installation ID from the client's MCP configuration.
}

// bind declares the shared --installation-id option.
func (target *workingSessionTarget) bind(flags *flag.FlagSet) {
	flags.StringVar(&target.installationID, "installation-id", "", "Installation ID from the agent-relay entry of the client's MCP configuration")
}

// open resolves the enrolled client and opens its registration file. An
// installation that is not enrolled on this host is refused, so the ID can
// never name an arbitrary file.
func (target workingSessionTarget) open() (mcpproxy.WorkingSessionFile, relay.AgentClient, error) {
	if target.installationID == "" {
		return mcpproxy.WorkingSessionFile{}, "", errors.New("--installation-id is required")
	}
	client, err := enrollclient.ClientForInstallationID(target.installationID)
	if err != nil {
		return mcpproxy.WorkingSessionFile{}, "", err
	}
	store, err := mcpproxy.OpenWorkingSessionFile(target.installationID, client)
	return store, client, err
}

// openForking opens the registration of a client whose replies can fork.
func (target workingSessionTarget) openForking() (mcpproxy.WorkingSessionFile, error) {
	store, client, err := target.open()
	if err == nil && !mcpproxy.CanForkWorkingSession(client) {
		err = fmt.Errorf("replies from the working session are available for Claude Code only; %s replies stay fresh turns", client)
	}
	return store, err
}
