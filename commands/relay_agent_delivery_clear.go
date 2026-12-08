// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"flag"

	"go.laravel.com/console"
)

// RelayAgentDeliveryClear removes the delivery settings: background turns
// become relay-only and pushes into sessions without approvals are refused.
//
// Example:
//
//	agent-relay relay:agent:delivery:clear --installation-id=<id>
type RelayAgentDeliveryClear struct {
	target deliveryTarget
}

// Name returns the command name.
func (*RelayAgentDeliveryClear) Name() string { return "relay:agent:delivery:clear" }

// Description explains the effect of clearing.
func (*RelayAgentDeliveryClear) Description() string {
	return "Restore relay-only background turns and refuse unprotected pushes"
}

// Flags declares the installation option.
func (command *RelayAgentDeliveryClear) Flags(flags *flag.FlagSet) {
	command.target.bind(flags)
}

// Run removes the settings; clearing absent settings succeeds.
func (command *RelayAgentDeliveryClear) Run(_ context.Context, c *console.Console) error {
	store, _, err := command.target.open()
	if err != nil {
		return err
	}
	if err := store.Clear(); err != nil {
		return err
	}
	c.Success("Cleared. Background turns are relay-only and unprotected pushes are refused.")
	return nil
}
