// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"flag"
	"fmt"
	"time"

	"go.laravel.com/console"

	"app/internal/relay/mcpproxy"
)

// RelayAgentDeliveryShow prints the delivery settings the bridge would use,
// after the same validation the bridge applies.
//
// Example:
//
//	agent-relay relay:agent:delivery:show --installation-id=<id>
type RelayAgentDeliveryShow struct {
	target deliveryTarget
}

// Name returns the command name.
func (*RelayAgentDeliveryShow) Name() string { return "relay:agent:delivery:show" }

// Description explains that the command reads the settings only.
func (*RelayAgentDeliveryShow) Description() string {
	return "Show the background-turn and unprotected-push settings"
}

// Flags declares the installation option.
func (command *RelayAgentDeliveryShow) Flags(flags *flag.FlagSet) {
	command.target.bind(flags)
}

// Run prints the settings or why they are unusable.
func (command *RelayAgentDeliveryShow) Run(_ context.Context, c *console.Console) error {
	store, _, err := command.target.open()
	if err != nil {
		return err
	}
	settings, err := store.Current()
	if err != nil {
		return fmt.Errorf("the settings are unusable, so background turns are relay-only and unprotected pushes refused; configure again: %w", err)
	}
	printDeliverySettings(c, settings)
	return nil
}

// printDeliverySettings prints one settings record.
func printDeliverySettings(c *console.Console, settings mcpproxy.DeliverySettings) {
	c.Linef("Background mode:        %s", settings.BackgroundMode)
	c.Linef("Background directory:   %s", settings.BackgroundDirectory)
	c.Linef("Background peers:       %s", formatPeers(settings.BackgroundPeers))
	c.Linef("Unprotected live:       %t", settings.AllowUnprotectedLive)
	c.Linef("Unprotected live peers: %s", formatPeers(settings.UnprotectedLivePeers))
	c.Linef("Work peers:             %s", formatPeers(settings.WorkPeers))
	if !settings.ConfiguredAt.IsZero() {
		c.Linef("Configured:             %s", settings.ConfiguredAt.Format(time.RFC3339))
	}
}
