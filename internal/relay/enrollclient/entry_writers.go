// SPDX-License-Identifier: MIT
// Version: 1.0.0

package enrollclient

import (
	"path/filepath"

	"app/internal/relay"
)

// entryWriter (adapter) writes a client's agent-relay MCP entry: the bridge
// executable and its arguments. Each client registers one; a new client
// adds an entry here and a reader in existingArgumentReaders.
type entryWriter func(home, bridgePath string, args []string) error

// entryWriters holds the writer of each client.
var entryWriters = map[relay.AgentClient]entryWriter{
	relay.ClientCodex: func(home, bridgePath string, args []string) error {
		return configureCodex(codexConfigurationPath(home), bridgePath, args)
	},
	relay.ClientClaude: func(_, bridgePath string, args []string) error { return configureClaude(bridgePath, args) },
	relay.ClientAntigravity: func(home, bridgePath string, args []string) error {
		return configureAntigravity(antigravityConfigurationPath(home), bridgePath, args)
	},
}

// claudeUserConfigPath is Claude Code's user configuration file.
func claudeUserConfigPath(home string) string { return filepath.Join(home, ".claude.json") }
