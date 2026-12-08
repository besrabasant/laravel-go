// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.laravel.com/console"

	"app/internal/relay/mcpproxy"
	"app/internal/relay/replydelivery"
)

// RelayAgentLiveSessionShow prints the live-session registration after the
// same validation the watcher applies before each offer.
//
// Example:
//
//	agent-relay relay:agent:live-session:show --installation-id=<id>
type RelayAgentLiveSessionShow struct {
	target liveSessionTarget
}

// Name returns the command name for showing the registration.
func (*RelayAgentLiveSessionShow) Name() string { return "relay:agent:live-session:show" }

// Description explains that the command reads the registration only.
func (*RelayAgentLiveSessionShow) Description() string {
	return "Show the open session relay messages are pushed into, if any"
}

// Flags declares the installation option.
func (command *RelayAgentLiveSessionShow) Flags(flags *flag.FlagSet) {
	command.target.bind(flags)
}

// Run prints the registration, that none exists, or why it is unusable.
func (command *RelayAgentLiveSessionShow) Run(_ context.Context, c *console.Console) error {
	store, _, err := command.target.open()
	if err != nil {
		return err
	}
	registration, err := store.CurrentRegistration()
	if errors.Is(err, replydelivery.ErrNoLiveSession) {
		c.Line("No live session is registered; relay messages go to background turns.")
		return nil
	}
	if err != nil {
		return fmt.Errorf("the registration is unusable, so messages go to background turns; register again: %w", err)
	}
	printLiveSession(c, registration)
	return printOffersFile(c, command.target.installationID, registration)
}

// printOffersFile names the file a watch-file session follows.
func printOffersFile(c *console.Console, installationID string, registration mcpproxy.LiveSessionRegistration) error {
	if !slices.Contains(registration.Channels, mcpproxy.LiveChannelWatch) {
		return nil
	}
	path, err := mcpproxy.LiveOffersPath(installationID)
	if err == nil {
		c.Linef("Watch:      agent-relay relay:agent:live-session:watch --installation-id=%s  (file: %s)", installationID, path)
	}
	return err
}

// printLiveSession prints one registration; empty targets are omitted.
func printLiveSession(c *console.Console, registration mcpproxy.LiveSessionRegistration) {
	if registration.ClaudeSessionID != "" {
		c.Linef("Session:    %s", registration.ClaudeSessionID)
	}
	if registration.Codex.Thread != "" {
		c.Linef("Thread:     %s", registration.Codex.Thread)
		c.Linef("Socket:     %s", registration.Codex.SocketPath)
	}
	c.Linef("Peers:      %s", formatPeers(registration.AllowedPeers))
	c.Linef("Channels:   %s", formatChannels(registration.Channels))
	c.Linef("Registered: %s (%s)", registration.RegisteredAt.Format(time.RFC3339), registration.Source)
}

// formatChannels lists channels separated by commas.
func formatChannels(channels []mcpproxy.LiveChannel) string {
	names := make([]string, len(channels))
	for index, channel := range channels {
		names[index] = string(channel)
	}
	return strings.Join(names, ", ")
}
