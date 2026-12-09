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
	"app/internal/relay/mcpproxy"
	"app/internal/relay/replydelivery"
)

// RelayAgentDeliveryConfigure replaces an installation's open-session-first
// settings: full background turns for named peers, and, for Codex only,
// pushes into a session without approvals from named peers. Only the user
// can run it: no MCP tool writes these settings, and without a terminal it
// needs --yes, so an agent's shell tool cannot widen its own reach.
//
// Example:
//
//	agent-relay relay:agent:delivery:configure --installation-id=<id> \
//	  --background-mode=full --background-directory="$PWD" --background-peer=12
type RelayAgentDeliveryConfigure struct {
	target          deliveryTarget
	mode            string
	directory       string
	backgroundPeers replydelivery.PeerAllowlist
	allowUnattended bool
	unattendedPeers replydelivery.PeerAllowlist
	workPeers       replydelivery.PeerAllowlist
	yes             bool
	interactive     func(*console.Console) bool // Overrides the terminal check in tests.
}

// Name returns the command name.
func (*RelayAgentDeliveryConfigure) Name() string { return "relay:agent:delivery:configure" }

// Description explains what the settings allow.
func (*RelayAgentDeliveryConfigure) Description() string {
	return "Configure full background turns and Codex pushes without approvals for named peers"
}

// Flags declares the settings; every option replaces the stored settings.
func (command *RelayAgentDeliveryConfigure) Flags(flags *flag.FlagSet) {
	command.target.bind(flags)
	flags.StringVar(&command.mode, "background-mode", "relay_only", "Background turns: relay_only (default) or full")
	flags.StringVar(&command.directory, "background-directory", "", "Absolute directory full background turns run in")
	flags.Func("background-peer", "Relay agent ID whose messages may start a full background turn; repeat for each peer", parsePeerInto(&command.backgroundPeers))
	flags.BoolVar(&command.allowUnattended, "allow-unprotected-live", false, "Codex only: let the listed peers push into a session that runs without approvals; see docs/security.md")
	flags.Func("unprotected-live-peer", "Relay agent ID allowed by --allow-unprotected-live; repeat for each peer", parsePeerInto(&command.unattendedPeers))
	flags.Func("work-peer", "Relay agent ID trusted to assign work: its live pushes ask the session to carry the request out within your rules; repeat for each peer", parsePeerInto(&command.workPeers))
	flags.BoolVar(&command.yes, "yes", false, "Configure without the interactive confirmation; for scripts only, never for an agent")
}

// Run validates, confirms, and stores the settings.
func (command *RelayAgentDeliveryConfigure) Run(ctx context.Context, c *console.Console) error {
	store, client, err := command.target.open()
	if err != nil {
		return err
	}
	settings, err := command.settings(client)
	if err != nil {
		return err
	}
	if err := confirmDelivery(ctx, c, command.yes, command.isInteractive(c), deliveryQuestion(settings)); err != nil {
		return err
	}
	if err := store.Save(settings); err != nil {
		return err
	}
	c.Success("Configured. The bridge reads these settings before each background turn and live push.")
	return nil
}

// settings builds the settings from the flags.
func (command *RelayAgentDeliveryConfigure) settings(client relay.AgentClient) (mcpproxy.DeliverySettings, error) {
	if err := command.checkUnprotected(client); err != nil {
		return mcpproxy.DeliverySettings{}, err
	}
	mode, err := replydelivery.ParseBackgroundMode(command.mode)
	if err != nil {
		return mcpproxy.DeliverySettings{}, err
	}
	builder := mcpproxy.NewDeliverySettingsBuilder().Background(mode).InDirectory(command.directory).
		ForBackgroundPeers(command.backgroundPeers...).AssignWorkFrom(command.workPeers...).At(time.Now())
	if command.allowUnattended {
		builder = builder.AllowUnprotectedLive(command.unattendedPeers...)
	}
	return builder.Build()
}

// checkUnprotected refuses unprotected pushes for clients other than Codex,
// so Claude sessions that skip permissions stay refused, and peers given
// without the opt-in flag.
func (command *RelayAgentDeliveryConfigure) checkUnprotected(client relay.AgentClient) error {
	switch {
	case command.allowUnattended && client != relay.ClientCodex:
		return errors.New("--allow-unprotected-live applies to Codex only; sessions of other clients without approvals stay refused")
	case !command.allowUnattended && len(command.unattendedPeers) > 0:
		return errors.New("--unprotected-live-peer needs --allow-unprotected-live")
	}
	return nil
}

// isInteractive reports whether the console is a terminal.
func (command *RelayAgentDeliveryConfigure) isInteractive(c *console.Console) bool {
	if command.interactive != nil {
		return command.interactive(c)
	}
	return interactiveTerminal(c)
}

// parsePeerInto returns a flag function appending a parsed peer to peers.
func parsePeerInto(peers *replydelivery.PeerAllowlist) func(string) error {
	return func(raw string) error {
		peer, err := replydelivery.ParsePeerID(raw)
		*peers = append(*peers, peer)
		return err
	}
}
