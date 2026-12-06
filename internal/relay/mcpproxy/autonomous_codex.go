// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// codexAutonomousArguments runs or resumes an isolated Codex relay thread.
func codexAutonomousArguments(prompt, workspace string, bridge autonomousBridge, sessionID string) []string {
	arguments := []string{"exec", "--cd", workspace, "--skip-git-repo-check", "--approve-for-me", "--ignore-user-config", "--json"}
	arguments = appendCodexRelayConfig(arguments, bridge)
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

// appendCodexRelayConfig installs only the enrolled relay MCP server for the child turn.
func appendCodexRelayConfig(arguments []string, bridge autonomousBridge) []string {
	arguments = append(arguments, "-c", "mcp_servers.agent-relay.command="+strconv.Quote(codexBridgeExecutablePath()))
	arguments = append(arguments, "-c", codexMCPArguments(bridge))
	return append(arguments, "-c", "mcp_servers.agent-relay.enabled=true")
}

// codexPromptArguments adds the session key before the message prompt.
func codexPromptArguments(prompt, sessionID string) []string {
	if sessionID == "" {
		return []string{prompt}
	}
	return []string{sessionID, prompt}
}

// codexBridgeExecutablePath matches the path installed by relay enrollment.
func codexBridgeExecutablePath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "agent-relay"
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "AgentRelay", "agent-relay.exe")
	}
	return filepath.Join(home, ".local", "bin", "agent-relay")
}

// codexMCPArguments serializes the enrolled relay bridge without importing user MCP servers.
func codexMCPArguments(bridge autonomousBridge) string {
	values := []string{"relay:agent:proxy", "--url", bridge.relayURL, "--installation-id=" + bridge.installationID, "--client", string(bridge.client)}
	for index := range values {
		values[index] = strconv.Quote(values[index])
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
