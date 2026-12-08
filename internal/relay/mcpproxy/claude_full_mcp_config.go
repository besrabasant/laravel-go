// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

// claudeUserConfig is the part of ~/.claude.json a full turn reads: the
// user-scope MCP servers and each project's local-scope servers.
type claudeUserConfig struct {
	MCPServers map[string]json.RawMessage `json:"mcpServers"`
	Projects   map[string]struct {
		MCPServers map[string]json.RawMessage `json:"mcpServers"`
	} `json:"projects"`
}

// claudeFullMCPConfig builds the --mcp-config JSON of a full turn: the
// user's servers, then the directory's local-scope servers, with
// agent-relay replaced by relay. Project .mcp.json servers are not included,
// because Claude asks the user to approve them and that approval cannot be
// checked here. The result may hold the user's server settings (for example
// environment values), so it is written owner-only and removed after the
// turn; it is never put on a command line.
//
// Example: {"mcpServers":{"docs":{...},"agent-relay":{"type":"stdio","command":"...","args":[...]}}}
func claudeFullMCPConfig(userConfigPath, directory string, relay childBridgeCommand) ([]byte, error) {
	config, err := readClaudeUserConfig(userConfigPath)
	if err != nil {
		return nil, err
	}
	servers := map[string]any{}
	addRawServers(servers, config.MCPServers)
	addRawServers(servers, config.Projects[directory].MCPServers)
	servers[serverNameAgentRelay] = map[string]any{"type": "stdio", "command": relay.executable, "args": relay.arguments,
		"env": map[string]string{autonomousChildEnvironment: "1"}}
	return json.Marshal(map[string]any{"mcpServers": servers})
}

// serverNameAgentRelay is the MCP server name enrollment installs.
const serverNameAgentRelay = "agent-relay"

// readClaudeUserConfig reads ~/.claude.json; a missing file has no servers.
func readClaudeUserConfig(path string) (claudeUserConfig, error) {
	var config claudeUserConfig
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return config, nil
	}
	if err != nil {
		return config, fmt.Errorf("read Claude user configuration: %w", err)
	}
	if err := json.Unmarshal(data, &config); err != nil {
		return config, fmt.Errorf("decode Claude user configuration: %w", err)
	}
	return config, nil
}

// addRawServers copies servers into target, later sources winning.
func addRawServers(target map[string]any, servers map[string]json.RawMessage) {
	for name, server := range servers {
		target[name] = server
	}
}
