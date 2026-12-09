// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"os"
	"slices"

	"app/internal/relay"
	"app/internal/relay/enrollclient"
	"app/internal/relay/setupdoctor"
)

// enrolledInventory (adapter) lists the apps in the installation registry.
type enrolledInventory struct{}

// Installations returns them in a stable order.
func (enrolledInventory) Installations() ([]setupdoctor.Installation, error) {
	enrolled, err := enrollclient.EnrolledInstallations()
	installations := make([]setupdoctor.Installation, 0, len(enrolled))
	for client, id := range enrolled {
		installations = append(installations, setupdoctor.Installation{Client: client, ID: id})
	}
	slices.SortFunc(installations, func(a, b setupdoctor.Installation) int { return compareText(a.Client, b.Client) })
	return installations, err
}

// entryCheck (adapter) finds the app's agent-relay MCP entry.
type entryCheck struct{}

// Run fails and blocks when the entry is missing.
func (entryCheck) Run(_ context.Context, installation setupdoctor.Installation) setupdoctor.Finding {
	entry, err := enrollclient.ReadEntry(relay.AgentClient(installation.Client))
	if err != nil || !entry.Found() {
		return failed("MCP entry", "No agent-relay entry in this app's MCP settings. Run agent-relay setup.", true)
	}
	return passed("MCP entry", "Found.")
}

// bridgeCheck (adapter) checks the entry's bridge program can run.
type bridgeCheck struct{}

// Run offers to reinstall the bridge and point the entry at it.
func (bridgeCheck) Run(_ context.Context, installation setupdoctor.Installation) setupdoctor.Finding {
	client := relay.AgentClient(installation.Client)
	entry, _ := enrollclient.ReadEntry(client)
	if executableFile(entry.Command) {
		return passed("Bridge program", entry.Command)
	}
	finding := failed("Bridge program", "The entry runs "+quoted(entry.Command)+", which is missing or not executable.", true)
	finding.Fix = func(ctx context.Context) error {
		executables, err := installAgentExecutables(ctx, "")
		if err != nil {
			return err
		}
		return enrollclient.RepointEntry(client, executables.bridgePath)
	}
	return finding
}

// claudeHookCheck (adapter) checks Claude Code's SessionStart hook when
// open-window delivery is on; other apps always pass.
type claudeHookCheck struct{}

// Run offers to install the hook.
func (claudeHookCheck) Run(_ context.Context, installation setupdoctor.Installation) setupdoctor.Finding {
	entry, _ := enrollclient.ReadEntry(relay.AgentClient(installation.Client))
	if installation.Client != string(relay.ClientClaude) || !slices.Contains(entry.Args, "--live-session-delivery") {
		return passed("Window watcher hook", "Not needed.")
	}
	if installed, err := enrollclient.HasClaudeSessionHook(); err != nil || installed {
		return hookFinding(err)
	}
	finding := failed("Window watcher hook", "Open-window delivery is on, but no SessionStart hook asks sessions to start the watcher.", false)
	finding.Fix = func(context.Context) error { return enrollclient.InstallClaudeSessionHook(entry.Command) }
	return finding
}

// hookFinding reports an installed hook or unreadable settings.
func hookFinding(err error) setupdoctor.Finding {
	if err != nil {
		return failed("Window watcher hook", err.Error(), false)
	}
	return passed("Window watcher hook", "Installed.")
}

// executableFile reports whether path is a regular executable file.
func executableFile(path string) bool {
	info, err := os.Stat(path)
	return path != "" && err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}
