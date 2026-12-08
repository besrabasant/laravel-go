// SPDX-License-Identifier: MIT
// Version: 1.0.0

package enrollclient

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"app/internal/relay"
)

// liveSessionFlagPrefix marks the bridge options a user adds to the
// agent-relay entry by hand (--live-session-delivery, --live-session-peer,
// --live-session-claim-timeout). Re-enrollment rewrites the entry, so these
// are carried over instead of silently turning live delivery off.
const liveSessionFlagPrefix = "live-session-"

// liveSessionValueFlags take a value, given as --name=value or --name value.
var liveSessionValueFlags = map[string]bool{"live-session-peer": true, "live-session-claim-timeout": true}

// existingArgumentReaders read the current agent-relay arguments of each
// client's MCP configuration; a missing or unreadable entry reads as none.
var existingArgumentReaders = map[relay.AgentClient]func(home string) []string{
	relay.ClientCodex:       func(home string) []string { return codexEntryArguments(codexConfigurationPath(home)) },
	relay.ClientClaude:      func(home string) []string { return jsonEntryArguments(filepath.Join(home, ".claude.json")) },
	relay.ClientAntigravity: func(home string) []string { return jsonEntryArguments(antigravityConfigurationPath(home)) },
}

// preservedLiveSessionOptions returns the live-session options of the
// client's current entry, in their original order.
//
// Example: [... "--live-session-delivery" "--live-session-peer" "12"] keeps
// "--live-session-delivery" "--live-session-peer" "12".
func preservedLiveSessionOptions(configuration clientConfiguration) []string {
	read := existingArgumentReaders[configuration.client]
	if read == nil {
		return nil
	}
	return liveSessionOptions(read(configuration.home))
}

// liveSessionOptions filters arguments down to the live-session options.
func liveSessionOptions(arguments []string) []string {
	var kept []string
	for index := 0; index < len(arguments); index++ {
		name, inline := flagName(arguments[index])
		if !strings.HasPrefix(name, liveSessionFlagPrefix) {
			continue
		}
		kept = append(kept, arguments[index])
		if !inline && liveSessionValueFlags[name] && index+1 < len(arguments) {
			index++
			kept = append(kept, arguments[index])
		}
	}
	return kept
}

// flagName returns an option's name without dashes and whether its value is
// inline (--name=value); a non-option returns "".
func flagName(argument string) (string, bool) {
	if !strings.HasPrefix(argument, "-") {
		return "", false
	}
	name, _, inline := strings.Cut(strings.TrimLeft(argument, "-"), "=")
	return name, inline
}

// jsonEntryArguments reads mcpServers.agent-relay.args from a JSON file.
func jsonEntryArguments(path string) []string {
	var config struct {
		MCPServers map[string]struct {
			Args []string `json:"args"`
		} `json:"mcpServers"`
	}
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &config) != nil {
		return nil
	}
	return config.MCPServers[serverName].Args
}

// codexEntryArguments reads mcp_servers.agent-relay.args from Codex's TOML.
func codexEntryArguments(path string) []string {
	config, err := readCodexConfiguration(path)
	if err != nil {
		return nil
	}
	servers, _ := config["mcp_servers"].(map[string]any)
	entry, _ := servers[serverName].(map[string]any)
	values, _ := entry["args"].([]any)
	arguments := make([]string, 0, len(values))
	for _, value := range values {
		if text, ok := value.(string); ok {
			arguments = append(arguments, text)
		}
	}
	return arguments
}
