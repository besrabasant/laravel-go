// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"errors"
	"flag"

	"app/internal/relay"
	"app/internal/relay/enrollclient"
	"app/internal/relay/mcpproxy"
)

// liveSessionTarget is the enrolled installation whose live-session
// registration a relay:agent:live-session command reads or changes. The
// provider is always the one enrolled for that installation, never an input.
type liveSessionTarget struct {
	installationID string // Installation ID from the client's MCP configuration.
}

// bind declares the shared --installation-id option.
func (target *liveSessionTarget) bind(flags *flag.FlagSet) {
	flags.StringVar(&target.installationID, "installation-id", "", "Installation ID from the agent-relay entry of the client's MCP configuration")
}

// open resolves the enrolled provider and opens its registration file. An
// installation that is not enrolled on this host is refused, so the ID can
// never name an arbitrary file.
func (target liveSessionTarget) open() (mcpproxy.LiveSessionFile, relay.AgentClient, error) {
	if target.installationID == "" {
		return mcpproxy.LiveSessionFile{}, "", errors.New("--installation-id is required")
	}
	client, err := enrollclient.ClientForInstallationID(target.installationID)
	if err != nil {
		return mcpproxy.LiveSessionFile{}, "", err
	}
	store, err := mcpproxy.OpenLiveSessionFile(target.installationID, client)
	return store, client, err
}
