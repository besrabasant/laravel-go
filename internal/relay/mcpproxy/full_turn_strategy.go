// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"os"
	"path/filepath"

	"app/internal/relay"
)

// fullTurnRequest is what a provider strategy needs to build one full turn.
// It carries identifiers and paths only, never message text.
type fullTurnRequest struct {
	prompt    string             // Full-turn prompt; identifiers only.
	directory string             // The agent's working directory.
	sessionID string             // Provider session to resume; "" starts one.
	relay     childBridgeCommand // Relay bridge scoped to the turn's conversation and sender.
	// scratch is an owner-only path the strategy may write for this turn,
	// such as a generated MCP configuration; the launcher removes it after.
	scratch string
}

// fullTurnStrategy builds the provider command of a full turn (strategy
// pattern, one per provider). An error means nothing was started.
type fullTurnStrategy interface {
	process(request fullTurnRequest) (providerProcess, error)
}

// fullTurnStrategyFactory creates a provider's strategy for the user's home.
type fullTurnStrategyFactory func(home string) fullTurnStrategy

// fullTurnStrategies registers the providers that can run full turns; a new
// provider is a new entry, not a new branch.
var fullTurnStrategies = map[relay.AgentClient]fullTurnStrategyFactory{
	relay.ClientCodex:       func(string) fullTurnStrategy { return codexFullTurn{} },
	relay.ClientClaude:      func(home string) fullTurnStrategy { return claudeFullTurn{userConfig: claudeUserConfigPath(home)} },
	relay.ClientAntigravity: func(string) fullTurnStrategy { return antigravityFullTurn{} },
}

// newFullAgentLauncher picks the bridge's provider strategy (factory) and
// returns false when the provider has none or the home directory is unknown.
func newFullAgentLauncher(bridge autonomousBridge, files autonomousWatcherFiles) (fullAgentLauncher, bool) {
	factory, supported := fullTurnStrategies[bridge.client]
	home, err := os.UserHomeDir()
	if !supported || err != nil {
		return fullAgentLauncher{}, false
	}
	return fullAgentLauncher{bridge: bridge, strategy: factory(home), sessions: fullSessionStore{path: files.fullSessionPath}, scratchDirectory: filepath.Dir(files.lockPath)}, true
}

// claudeUserConfigPath is Claude Code's per-user configuration, which holds
// the user's and the per-project (local scope) MCP servers.
func claudeUserConfigPath(home string) string {
	return filepath.Join(home, ".claude.json")
}
