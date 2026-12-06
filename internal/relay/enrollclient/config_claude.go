// SPDX-License-Identifier: MIT
// Version: 1.0.0

package enrollclient

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
)

// configureClaude installs the user-scoped MCP entry using Claude Code's supported CLI.
func configureClaude(bridgePath string, args []string) error {
	data, err := json.Marshal(map[string]any{"type": "stdio", "command": bridgePath, "args": args})
	if err != nil {
		return err
	}
	removeClaudeEntry()
	return addClaudeEntry(string(data))
}

// removeClaudeEntry replaces the previous relay entry while leaving unrelated entries untouched.
func removeClaudeEntry() {
	command := exec.Command("claude", "mcp", "remove", serverName, "--scope", "user")
	_ = command.Run()
}

// addClaudeEntry installs the encoded relay server and preserves CLI diagnostics on failure.
func addClaudeEntry(data string) error {
	command := exec.Command("claude", "mcp", "add-json", serverName, data, "--scope", "user")
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("configure Claude Code MCP server: %w: %s", err, bytes.TrimSpace(output))
	}
	return nil
}
