// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"encoding/json"
	"strconv"
	"strings"

	"app/internal/relay/replydelivery"
)

// codexAutonomousArguments runs or resumes an isolated Codex relay thread.
// Fresh and resumed turns get the same lockdown: a read-only sandbox, no
// built-in shell, web, browser, app, plugin or memory tools, and only the
// five relay tools of the agent-relay server, approved without a prompt.
func codexAutonomousArguments(prompt, workspace string, bridge autonomousBridge, sessionID string) []string {
	arguments := codexRestrictedExecOptions(workspace, bridge)
	arguments = appendCodexResumeCommand(arguments, sessionID)
	return append(arguments, codexPromptArguments(prompt, sessionID)...)
}

// codexForkProcess forks the registered working session into a new thread
// with the same restrictions as fresh turns. Codex finds sessions by ID
// regardless of directory, so the fork runs in the conversation's private
// workspace rather than the registered directory, and --ephemeral keeps the
// forked thread off disk.
//
// Example arguments:
//
//	exec --cd <workspace> --skip-git-repo-check --approve-for-me --ignore-user-config --json
//	-c <relay MCP server> --ephemeral fork <working-id> <prompt>
func codexForkProcess(prompt string, session replydelivery.WorkingSession, workspace string, bridge autonomousBridge) providerProcess {
	arguments := append(codexRestrictedExecOptions(workspace, bridge), "--ephemeral", "fork", string(session.ID), prompt)
	return providerProcess{executable: "codex", arguments: arguments, directory: workspace}
}

// codexRestrictedExecOptions are the exec options every Codex reply turn
// uses: the private workspace, no user configuration, JSONL events, the
// reply-turn lockdown, and only the relay MCP server's relay tools.
func codexRestrictedExecOptions(workspace string, bridge autonomousBridge) []string {
	arguments := []string{"exec", "--cd", workspace, "--skip-git-repo-check", "--ignore-user-config", "--json"}
	arguments = appendCodexLockdown(arguments)
	arguments = appendCodexRelayConfig(arguments, bridge)
	return appendCodexRelayToolPolicy(arguments)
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
	command := newChildBridgeCommand(bridge)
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
