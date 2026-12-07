// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"flag"

	"go.laravel.com/console"
)

// RelayAgentWorkingSessionClear stops relay replies from forking a working
// session; later replies run as fresh relay-only turns.
//
// Example:
//
//	agent-relay relay:agent:working-session:clear --installation-id=<id>
type RelayAgentWorkingSessionClear struct {
	target workingSessionTarget
}

// Name returns the command name for clearing the registration.
func (*RelayAgentWorkingSessionClear) Name() string { return "relay:agent:working-session:clear" }

// Description explains the effect of clearing.
func (*RelayAgentWorkingSessionClear) Description() string {
	return "Stop relay replies from forking a working session"
}

// Flags declares the installation option.
func (command *RelayAgentWorkingSessionClear) Flags(flags *flag.FlagSet) {
	command.target.bind(flags)
}

// Run removes the registration; clearing an absent one succeeds.
func (command *RelayAgentWorkingSessionClear) Run(_ context.Context, c *console.Console) error {
	store, _, err := command.target.open()
	if err != nil {
		return err
	}
	if err := store.ClearWorkingSession(); err != nil {
		return err
	}
	c.Success("Cleared. Relay replies run as fresh turns.")
	return nil
}
