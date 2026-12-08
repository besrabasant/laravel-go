// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"encoding/json"
	"strconv"
	"strings"
)

// codexAutonomousArguments runs or resumes an isolated Codex relay thread.
// Fresh and resumed turns get the same lockdown: a read-only sandbox, no
// built-in shell, web, browser, app, plugin or memory tools, and only the
// five relay tools of the agent-relay server, approved without a prompt.
func codexAutonomousArguments(prompt, workspace string, bridge autonomousBridge, sessionID string) []string {
	arguments := []string{"exec", "--cd", workspace, "--skip-git-repo-check", "--ignore-user-config", "--json"}
	arguments = appendCodexLockdown(arguments)
	arguments = appendCodexRelayConfig(arguments, bridge)
	arguments = appendCodexRelayToolPolicy(arguments)
	arguments = appendCodexResumeCommand(arguments, sessionID)
	return append(arguments, codexPromptArguments(prompt, sessionID)...)
}

// appendCodexResumeCommand places the subcommand after options shared with exec.
func appendCodexResumeCommand(arguments []string, sessionID string) []string {
	if sessionID != "" {
		return append(arguments, "resume")
	}
	return arguments
}

// appendCodexRelayConfig installs only the enrolled relay MCP server for the
// child turn. Codex ignores the user's config here, so the bridge command,
// including the parent's draft-PQ opt-in, must be supplied explicitly.
func appendCodexRelayConfig(arguments []string, bridge autonomousBridge) []string {
	return appendCodexRelayCommand(arguments, newChildBridgeCommand(bridge))
}

// appendCodexRelayCommand sets the agent-relay MCP server to command. The
// -c overrides replace the user's own agent-relay entry when Codex also
// reads the user's config, as full turns do.
func appendCodexRelayCommand(arguments []string, command childBridgeCommand) []string {
	arguments = append(arguments, "-c", "mcp_servers.agent-relay.command="+strconv.Quote(command.executable))
	arguments = append(arguments, "-c", codexMCPArguments(command))
	return append(arguments, "-c", "mcp_servers.agent-relay.enabled=true")
}

// codexPromptArguments adds the session key before the message prompt.
func codexPromptArguments(prompt, sessionID string) []string {
	if sessionID == "" {
		return []string{prompt}
	}
	return []string{sessionID, prompt}
}

// codexMCPArguments serializes the enrolled relay bridge without importing user MCP servers.
func codexMCPArguments(command childBridgeCommand) string {
	values := make([]string, len(command.arguments))
	for index, argument := range command.arguments {
		values[index] = strconv.Quote(argument)
	}
	return "mcp_servers.agent-relay.args=[" + strings.Join(values, ",") + "]"
}

// codexSessionID extracts the persistent thread identifier from Codex JSONL events.
func codexSessionID(line string) string {
	var event struct {
		Type     string `json:"type"`
		ThreadID string `json:"thread_id"`
	}
	if json.Unmarshal([]byte(normalizeProviderOutput(line)), &event) != nil || event.Type != "thread.started" {
		return ""
	}
	return event.ThreadID
}
