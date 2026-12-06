// SPDX-License-Identifier: MIT
// Version: 1.0.0

package enrollclient

import (
	"fmt"
	"os"

	"github.com/pelletier/go-toml/v2"
)

// configureCodex writes the relay bridge entry without replacing other Codex MCP servers.
func configureCodex(path, bridgePath string, args []string) error {
	config, err := readCodexConfiguration(path)
	if err != nil {
		return err
	}
	setMCPServer(config, "mcp_servers", bridgePath, args)
	return writeCodexConfiguration(path, config)
}

// readCodexConfiguration loads existing TOML or an empty settings map.
func readCodexConfiguration(path string) (map[string]any, error) {
	config := map[string]any{}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return config, nil
	}
	if err != nil {
		return nil, err
	}
	if err := toml.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("read Codex config: %w", err)
	}
	return config, nil
}

// writeCodexConfiguration encodes TOML and installs it with private permissions.
func writeCodexConfiguration(path string, config map[string]any) error {
	data, err := toml.Marshal(config)
	if err != nil {
		return fmt.Errorf("encode Codex config: %w", err)
	}
	return writePrivate(path, data)
}
