// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"

	"app/internal/relay/replydelivery"
)

// autonomousChildEnvironment marks processes started by the watcher (reply
// turns and reachability probes) so their own bridges never start a watcher.
const autonomousChildEnvironment = "AGENT_RELAY_AUTONOMOUS_CHILD"

// childBridgeCommand is the relay bridge command line a Codex reply turn or a
// Claude fork configures for itself. The reachability probe starts this same command, so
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

// OnlyConversationFlag is the relay:agent:proxy option that limits a
// reply-turn child bridge to one relay conversation. The bridge accepts it
// only from a process carrying the autonomous-child marker.
const OnlyConversationFlag = "only-conversation"

// OnlyPeerFlag names the sender a scoped reply-turn child bridge answers;
// it is accepted only together with [OnlyConversationFlag].
const OnlyPeerFlag = "only-peer"

// newScopedChildBridgeCommand is [newChildBridgeCommand] limited to the
// conversation of one message and to answering its sender, for forked
// reply turns.
//
// Example arguments:
//
//	relay:agent:proxy --url https://relay.example --installation-id=<id> --client claude --only-conversation=9 --only-peer=12
func newScopedChildBridgeCommand(bridge autonomousBridge, message replydelivery.Message) childBridgeCommand {
	command := newChildBridgeCommand(bridge)
	command.arguments = append(command.arguments,
		"--"+OnlyConversationFlag+"="+strconv.FormatInt(int64(message.ConversationID), 10),
		"--"+OnlyPeerFlag+"="+strconv.FormatInt(int64(message.Sender), 10))
	return command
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

// InBackgroundRun reports whether this process belongs to a relay
// background run rather than to the user's own session.
func InBackgroundRun() bool { return os.Getenv(autonomousChildEnvironment) == "1" }
