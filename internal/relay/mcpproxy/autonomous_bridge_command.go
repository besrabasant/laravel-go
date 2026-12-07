// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"os"
	"path/filepath"
	"runtime"
)

// autonomousChildEnvironment marks processes started by the watcher (reply
// turns and reachability probes) so their own bridges never start a watcher.
const autonomousChildEnvironment = "AGENT_RELAY_AUTONOMOUS_CHILD"

// childBridgeCommand is the relay bridge command line a Codex reply turn
// configures for itself. The reachability probe starts this same command, so
// a passing probe means the turn's relay tools will start too.
type childBridgeCommand struct {
	executable string   // Installed agent-relay binary.
	arguments  []string // relay:agent:proxy arguments, never containing secrets.
}

// newChildBridgeCommand mirrors the MCP entry enrollment writes for the
// installation. The draft-PQ opt-in is added only when the parent bridge
// itself was started with it; the child never gains an opt-in the user did
// not give.
//
// Example arguments:
//
//	relay:agent:proxy --url https://relay.example --installation-id=<id> --client codex --allow-experimental-pq-mls
func newChildBridgeCommand(bridge autonomousBridge) childBridgeCommand {
	arguments := []string{"relay:agent:proxy", "--url", bridge.relayURL, "--installation-id=" + bridge.installationID, "--client", string(bridge.client)}
	if bridge.allowExperimentalPQMLS {
		arguments = append(arguments, "--allow-experimental-pq-mls")
	}
	return childBridgeCommand{executable: installedBridgeExecutablePath(), arguments: arguments}
}

// installedBridgeExecutablePath matches the path used when enrollment installs the local bridge.
func installedBridgeExecutablePath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "agent-relay"
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "AgentRelay", "agent-relay.exe")
	}
	return filepath.Join(home, ".local", "bin", "agent-relay")
}

// autonomousChildProcessEnvironment returns the parent environment plus the
// marker that stops the child's bridge from starting its own watcher.
func autonomousChildProcessEnvironment() []string {
	return append(os.Environ(), autonomousChildEnvironment+"=1")
}
