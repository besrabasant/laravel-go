// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"flag"

	"go.laravel.com/console"
)

// RelayAgentLiveSessionClear stops pushing relay messages into an open
// session; later messages go straight to background turns.
//
// Example:
//
//	agent-relay relay:agent:live-session:clear --installation-id=<id>
type RelayAgentLiveSessionClear struct {
	target liveSessionTarget
}

// Name returns the command name for clearing the registration.
func (*RelayAgentLiveSessionClear) Name() string { return "relay:agent:live-session:clear" }

// Description explains the effect of clearing.
func (*RelayAgentLiveSessionClear) Description() string {
	return "Stop pushing relay messages into an open session"
}

// Flags declares the installation option.
func (command *RelayAgentLiveSessionClear) Flags(flags *flag.FlagSet) {
	command.target.bind(flags)
}

// Run removes the registration; clearing an absent one succeeds.
func (command *RelayAgentLiveSessionClear) Run(_ context.Context, c *console.Console) error {
	store, _, err := command.target.open()
	if err != nil {
		return err
	}
	if err := store.ClearLiveSession(); err != nil {
		return err
	}
	c.Success("Cleared. Relay messages go to background turns.")
	return nil
}
