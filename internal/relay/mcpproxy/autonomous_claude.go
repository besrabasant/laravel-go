// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"encoding/json"

	"app/internal/relay/replydelivery"
)

// autonomousRelayTools lists the only Agent Relay MCP tools that Claude and
// Codex background reply sessions may call.
var autonomousRelayTools = []string{
	"who_am_i", "read_inbox", "read_conversation", "send_message", "acknowledge_message",
}

// claudeAutonomousArguments creates or resumes a persistent Claude relay conversation.
func claudeAutonomousArguments(prompt, sessionID string) []string {
	arguments := appendClaudeResumeArgument(claudeRestrictedOptions(), sessionID)
	return appendClaudeRelayToolsAndPrompt(arguments, prompt)
}

// claudeForkProcess forks the registered working session without writing
// into it: --fork-session gives the turn a new session ID and
// --no-session-persistence keeps that fork off disk. Claude finds a session
// by the project directory it runs in, so the turn runs in the registered
// directory; built-in tools stay disabled, so it cannot read or write files
// there. --strict-mcp-config with the enrolled relay bridge keeps project
// MCP servers of that directory out of the turn.
//
// Example arguments:
//
//	-p ... --resume <working-id> --fork-session --no-session-persistence
//	--strict-mcp-config --mcp-config <relay-only JSON> --allowedTools ... -- <prompt>
func claudeForkProcess(prompt string, session replydelivery.WorkingSession, _ string, bridge autonomousBridge) providerProcess {
	arguments := append(claudeRestrictedOptions(), "--resume", string(session.ID), "--fork-session", "--no-session-persistence")
	arguments = append(arguments, "--strict-mcp-config", "--mcp-config", claudeRelayMCPConfig(newChildBridgeCommand(bridge)))
	arguments = appendClaudeRelayToolsAndPrompt(arguments, prompt)
	return providerProcess{executable: "claude", arguments: arguments, directory: session.Directory}
}

// claudeRestrictedOptions are the print-mode options every Claude reply turn
// uses: no built-in tools, no permission prompts, and stream-json output,
// which Claude accepts in print mode only together with --verbose.
func claudeRestrictedOptions() []string {
	return []string{"-p", "--permission-mode", "default", "--tools", "", "--permission-prompts", "none", "--output-format", "stream-json", "--verbose"}
}

// appendClaudeRelayToolsAndPrompt allowlists the five relay tools and ends
// the options before the prompt.
func appendClaudeRelayToolsAndPrompt(arguments []string, prompt string) []string {
	for _, tool := range autonomousRelayTools {
		arguments = append(arguments, "--allowedTools", "mcp__agent-relay__"+tool)
	}
	return append(arguments, "--", prompt)
}

// appendClaudeResumeArgument leaves new sessions unassigned and resumes saved transcripts.
func appendClaudeResumeArgument(arguments []string, sessionID string) []string {
	if sessionID == "" {
		return arguments
	}
	return append(arguments, "--resume", sessionID)
}

// claudeRelayMCPConfig serializes the enrolled relay bridge as Claude's
// --mcp-config JSON, under the server name the allowlisted tools use.
func claudeRelayMCPConfig(command childBridgeCommand) string {
	server := map[string]any{"command": command.executable, "args": command.arguments}
	// Marshalling maps of strings cannot fail.
	encoded, _ := json.Marshal(map[string]any{"mcpServers": map[string]any{"agent-relay": server}})
	return string(encoded)
}

// claudeSessionID reads the session ID from Claude's streaming initialization event.
func claudeSessionID(line string) string {
	var event struct {
		Type      string `json:"type"`
		Subtype   string `json:"subtype"`
		SessionID string `json:"session_id"`
	}
	if json.Unmarshal([]byte(normalizeProviderOutput(line)), &event) != nil || event.Type != "system" || event.Subtype != "init" {
		return ""
	}
	return event.SessionID
}
