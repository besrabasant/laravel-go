// SPDX-License-Identifier: MIT
// Version: 1.0.0

package enrollclient

import (
	"encoding/json"
	"fmt"
	"os"
)

// configureAntigravity writes its MCP entry while preserving unrelated configured servers.
func configureAntigravity(path, bridgePath string, args []string) error {
	config, err := readAntigravityConfiguration(path)
	if err != nil {
		return err
	}
	setMCPServer(config, "mcpServers", bridgePath, args)
	return writeAntigravityConfiguration(path, config)
}

// readAntigravityConfiguration loads existing JSON or an empty settings map.
func readAntigravityConfiguration(path string) (map[string]any, error) {
	config := map[string]any{}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return config, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("read Antigravity MCP config: %w", err)
	}
	return config, nil
}

// writeAntigravityConfiguration encodes JSON and installs it with private permissions.
func writeAntigravityConfiguration(path string, config map[string]any) error {
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return fmt.Errorf("encode Antigravity config: %w", err)
	}
	return writePrivate(path, append(data, '\n'))
}
