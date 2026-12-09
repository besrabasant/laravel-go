// SPDX-License-Identifier: MIT
// Version: 1.0.0

package enrollclient

import (
	"encoding/json"
	"fmt"
	"os"

	"app/internal/relay"
)

// Entry is a client's agent-relay MCP entry: the bridge program and its
// arguments. A missing or unreadable entry is the zero Entry.
type Entry struct {
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

// Found reports whether the client has an agent-relay entry.
func (entry Entry) Found() bool { return entry.Command != "" || len(entry.Args) > 0 }

// entryReaders read each client's agent-relay entry (adapters). A new
// client adds one here and a writer in entryWriters.
var entryReaders = map[relay.AgentClient]func(home string) Entry{
	relay.ClientCodex:       func(home string) Entry { return codexEntry(codexConfigurationPath(home)) },
	relay.ClientClaude:      func(home string) Entry { return jsonEntry(claudeUserConfigPath(home)) },
	relay.ClientAntigravity: func(home string) Entry { return jsonEntry(antigravityConfigurationPath(home)) },
}

// ReadEntry reads the client's agent-relay entry.
func ReadEntry(client relay.AgentClient) (Entry, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Entry{}, fmt.Errorf("find user home: %w", err)
	}
	read, ok := entryReaders[client]
	if !ok {
		return Entry{}, fmt.Errorf("unsupported client %q", client)
	}
	return read(home), nil
}

// RepointEntry makes the client's entry run bridgePath, keeping its arguments.
func RepointEntry(client relay.AgentClient, bridgePath string) error {
	entry, err := ReadEntry(client)
	if err != nil || !entry.Found() {
		return fmt.Errorf("the agent-relay entry of %s was not found; run agent-relay setup", client)
	}
	home, _ := os.UserHomeDir()
	return entryWriters[client](home, bridgePath, entry.Args)
}

// jsonEntry reads mcpServers.agent-relay from a JSON file.
func jsonEntry(path string) Entry {
	var config struct {
		MCPServers map[string]Entry `json:"mcpServers"`
	}
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &config) != nil {
		return Entry{}
	}
	return config.MCPServers[serverName]
}

// codexEntry reads mcp_servers.agent-relay from Codex's TOML.
func codexEntry(path string) Entry {
	config, err := readCodexConfiguration(path)
	if err != nil {
		return Entry{}
	}
	servers, _ := config["mcp_servers"].(map[string]any)
	entry, _ := servers[serverName].(map[string]any)
	command, _ := entry["command"].(string)
	return Entry{Command: command, Args: stringsOf(entry["args"])}
}

// stringsOf keeps the strings of a decoded list.
func stringsOf(value any) []string {
	values, _ := value.([]any)
	texts := make([]string, 0, len(values))
	for _, value := range values {
		if text, ok := value.(string); ok {
			texts = append(texts, text)
		}
	}
	return texts
}
