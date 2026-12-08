// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"flag"
	"slices"
	"strings"

	"go.laravel.com/console"

	"app/internal/relay"
	"app/internal/relay/bridgescan"
	"app/internal/relay/enrollclient"
	"app/internal/relay/mcpproxy"
	"app/internal/relay/processdoctor"
)

// RelayAgentStatus shows, per enrolled client, how relay messages reach it:
// running bridges and whether they run a replaced binary, the watcher lock
// holder, the open-session registration, the delivery settings and the
// latest deliveries. It is read-only and prints no message text.
//
// Example:
//
//	agent-relay relay:agent:status
//	agent-relay relay:agent:status --client=codex
type RelayAgentStatus struct {
	client string
}

// Name returns the command name.
func (*RelayAgentStatus) Name() string { return "relay:agent:status" }

// Description explains the report.
func (*RelayAgentStatus) Description() string {
	return "Show how relay messages reach each enrolled agent: bridges, watcher, open session, settings, latest deliveries"
}

// Flags declares the optional client filter.
func (command *RelayAgentStatus) Flags(flags *flag.FlagSet) {
	flags.StringVar(&command.client, "client", "", "Show only this client (claude, codex or antigravity)")
}

// Run prints one block per enrolled client.
func (command *RelayAgentStatus) Run(_ context.Context, c *console.Console) error {
	installations, err := enrollclient.EnrolledInstallations()
	if err != nil {
		return err
	}
	clients := sortedClients(installations, command.client)
	if len(clients) == 0 {
		c.Line("No matching client is enrolled on this host.")
	}
	for _, client := range clients {
		command.printClient(c, relay.AgentClient(client), installations[client])
	}
	return nil
}

// sortedClients lists enrolled clients, filtered to only when given.
func sortedClients(installations map[string]string, only string) []string {
	clients := make([]string, 0, len(installations))
	for client := range installations {
		if only == "" || strings.EqualFold(client, only) {
			clients = append(clients, client)
		}
	}
	slices.Sort(clients)
	return clients
}

// printClient prints one client's block.
func (command *RelayAgentStatus) printClient(c *console.Console, client relay.AgentClient, installationID string) {
	c.Linef("%s (installation sha256:%s)", client, processdoctor.HashInstallationID(installationID))
	status, err := mcpproxy.ReadDeliveryStatus(installationID, client)
	scanner := bridgescan.ProcScanner{Root: "/proc"}
	printBridges(c, scanner, installationID, status.LockPath)
	printRegistration(c, status)
	if err != nil {
		c.Linef("  Settings:     unreadable (%v)", err)
	} else {
		printSettings(c, status.Settings)
	}
	printRecent(c, status.Recent)
	c.Line("")
}
