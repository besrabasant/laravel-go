// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"os"
	"os/exec"

	"app/internal/relay"
	"app/internal/relay/setupwizard"
)

// setupClient is how setup finds one agent client: its product name and
// the command it installs. A new client adds one entry.
type setupClient struct {
	kind       relay.AgentClient
	label      string
	executable string
}

// setupClients lists the supported clients in the order setup offers them.
var setupClients = []setupClient{
	{kind: relay.ClientClaude, label: "Claude Code", executable: "claude"},
	{kind: relay.ClientCodex, label: "Codex", executable: "codex"},
	{kind: relay.ClientAntigravity, label: "Antigravity", executable: "agy"},
}

// pathDetector (adapter) finds clients whose command is on PATH.
type pathDetector struct{}

// Installed lists the clients found, named "<product> on <host>", a name
// peers can show (letters, digits, dots, dashes and spaces only).
func (pathDetector) Installed() []setupwizard.Client {
	host, _ := os.Hostname()
	found := make([]setupwizard.Client, 0, len(setupClients))
	for _, client := range setupClients {
		if _, err := exec.LookPath(client.executable); err == nil {
			found = append(found, setupwizard.Client{Kind: client.kind, Label: client.label, Name: agentName(client.label, host)})
		}
	}
	return found
}

// agentName is the product name with the host, within the relay's limit.
func agentName(label, host string) string {
	if len(host) > 40 {
		host = host[:40]
	}
	if host == "" {
		return label
	}
	return label + " on " + host
}

// clientLabel is the product name of a client, or the name itself.
func clientLabel(kind string) string {
	for _, client := range setupClients {
		if string(client.kind) == kind {
			return client.label
		}
	}
	return kind
}
