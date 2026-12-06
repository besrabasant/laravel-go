// SPDX-License-Identifier: MIT
// Version: 1.0.0

package enrollclient

import "path/filepath"

// bridgeArguments builds the shared secure bridge arguments, including explicit draft-suite consent.
func bridgeArguments(configuration clientConfiguration) []string {
	return []string{"relay:agent:proxy", "--url", configuration.relayURL, "--installation-id=" + configuration.installationID, "--client", string(configuration.client), "--allow-experimental-pq-mls"}
}

// codexConfigurationPath returns Codex's user-scoped MCP settings path.
func codexConfigurationPath(home string) string {
	return filepath.Join(home, ".codex", "config.toml")
}

// antigravityConfigurationPath returns Antigravity's user-scoped MCP settings path.
func antigravityConfigurationPath(home string) string {
	return filepath.Join(home, ".gemini", "config", "mcp_config.json")
}

// setMCPServer updates one named stdio MCP entry while preserving sibling servers.
func setMCPServer(config map[string]any, key, bridgePath string, args []string) {
	servers, _ := config[key].(map[string]any)
	if servers == nil {
		servers = map[string]any{}
	}
	servers[serverName] = map[string]any{"command": bridgePath, "args": args}
	config[key] = servers
}
