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

// deliveryTarget is the enrolled installation whose delivery settings a
// relay:agent:delivery command reads or changes. An installation that is not
// enrolled on this host is refused, so the ID can never name another file.
type deliveryTarget struct {
	installationID string // Installation ID from the client's MCP configuration.
}

// bind declares the shared --installation-id option.
func (target *deliveryTarget) bind(flags *flag.FlagSet) {
	flags.StringVar(&target.installationID, "installation-id", "", "Installation ID from the agent-relay entry of the client's MCP configuration")
}

// open resolves the enrolled client and opens its settings file.
func (target deliveryTarget) open() (mcpproxy.DeliverySettingsFile, relay.AgentClient, error) {
	if target.installationID == "" {
		return mcpproxy.DeliverySettingsFile{}, "", errors.New("--installation-id is required")
	}
	client, err := enrollclient.ClientForInstallationID(target.installationID)
	if err != nil {
		return mcpproxy.DeliverySettingsFile{}, "", err
	}
	store, err := mcpproxy.OpenDeliverySettingsFile(target.installationID)
	return store, client, err
}
