// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"errors"
	"flag"
	"time"

	"go.laravel.com/console"

	"app/internal/relay"
	"app/internal/relay/enrollclient"
	"app/internal/relay/livesession"
	"app/internal/relay/mcpproxy"
)

// RelayAgentLiveSessionWatch prints one line per relay message offered to
// the session through the watch-file channel, until it is stopped. A
// session runs it with its own background monitor (for example Claude
// Code's Monitor tool), so a new line wakes the session.
//
// Example:
//
//	agent-relay relay:agent:live-session:watch --client=claude
type RelayAgentLiveSessionWatch struct {
	installationID string
	client         string
	interval       time.Duration
}

// Name returns the command name for following offers.
func (*RelayAgentLiveSessionWatch) Name() string { return "relay:agent:live-session:watch" }

// Description explains what the command prints.
func (*RelayAgentLiveSessionWatch) Description() string {
	return "Print a line for each relay message offered to this session (metadata only), for a session's background monitor"
}

// Flags declares the installation or client and the check interval.
func (command *RelayAgentLiveSessionWatch) Flags(flags *flag.FlagSet) {
	flags.StringVar(&command.installationID, "installation-id", "", "Installation ID from the agent-relay entry of the client's MCP configuration")
	flags.StringVar(&command.client, "client", "", "Enrolled client (claude, codex or antigravity) whose installation to watch, instead of --installation-id")
	flags.DurationVar(&command.interval, "interval", time.Second, "How often to check for new offers")
}

// Run follows the offer file until the command is stopped.
func (command *RelayAgentLiveSessionWatch) Run(ctx context.Context, c *console.Console) error {
	installationID, err := command.resolveInstallation()
	if err != nil {
		return err
	}
	path, err := mcpproxy.LiveOffersPath(installationID)
	if err != nil {
		return err
	}
	return livesession.NewWatchFileFollower(path, command.interval).Follow(ctx, func(offer livesession.WatchFileOffer) {
		c.Linef("Relay message from %s in conversation %d (message %d): read it with read_inbox, then reply and acknowledge.",
			offer.From, offer.ConversationID, offer.MessageID)
	})
}

// resolveInstallation takes --installation-id, or finds the installation
// enrolled for --client; either must be an installation of this host.
func (command *RelayAgentLiveSessionWatch) resolveInstallation() (string, error) {
	if command.installationID != "" {
		_, err := enrollclient.ClientForInstallationID(command.installationID)
		return command.installationID, err
	}
	if command.client == "" {
		return "", errors.New("--installation-id or --client is required")
	}
	client, err := relay.ParseAgentClient(command.client)
	if err != nil {
		return "", err
	}
	return enrollclient.InstallationIDForClient(client)
}
