// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/console"

	"app/internal/relay/replydelivery"
)

// RelayAgentWorkingSessionShow prints the registration the watcher would
// use, after the same validation the watcher applies before each fork.
//
// Example:
//
//	agent-relay relay:agent:working-session:show --installation-id=<id>
type RelayAgentWorkingSessionShow struct {
	target workingSessionTarget
}

// Name returns the command name for showing the registration.
func (*RelayAgentWorkingSessionShow) Name() string { return "relay:agent:working-session:show" }

// Description explains that the command reads the registration only.
func (*RelayAgentWorkingSessionShow) Description() string {
	return "Show the working session relay replies fork, if any"
}

// Flags declares the installation option.
func (command *RelayAgentWorkingSessionShow) Flags(flags *flag.FlagSet) {
	command.target.bind(flags)
}

// Run prints the registration, that none exists, or why it is unusable.
func (command *RelayAgentWorkingSessionShow) Run(_ context.Context, c *console.Console) error {
	store, _, err := command.target.open()
	if err != nil {
		return err
	}
	session, err := store.CurrentWorkingSession()
	if errors.Is(err, replydelivery.ErrNoWorkingSession) {
		c.Line("No working session is registered; relay replies run as fresh turns.")
		return nil
	}
	if err != nil {
		return fmt.Errorf("the registration is unusable, so replies run as fresh turns; register again: %w", err)
	}
	printWorkingSession(c, session)
	return nil
}

// printWorkingSession prints one registration.
func printWorkingSession(c *console.Console, session replydelivery.WorkingSession) {
	c.Linef("Session:    %s", session.ID)
	c.Linef("Directory:  %s", session.Directory)
	c.Linef("Peers:      %s", formatPeers(session.AllowedPeers))
	c.Linef("Registered: %s", session.RegisteredAt.Format(time.RFC3339))
}

// formatPeers lists relay agent IDs separated by commas.
func formatPeers(peers replydelivery.PeerAllowlist) string {
	values := make([]string, len(peers))
	for index, peer := range peers {
		values[index] = strconv.FormatInt(int64(peer), 10)
	}
	return strings.Join(values, ", ")
}
