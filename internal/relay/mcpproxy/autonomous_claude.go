// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import "encoding/json"

// autonomousRelayTools lists the only Agent Relay MCP tools that Claude and
// Codex background reply sessions may call.
var autonomousRelayTools = []string{
	"who_am_i", "read_inbox", "read_conversation", "send_message", "acknowledge_message",
}

// claudeAutonomousArguments creates or resumes a persistent Claude relay conversation.
func claudeAutonomousArguments(prompt, sessionID string) []string {
	arguments := appendClaudeResumeArgument(claudeRestrictedOptions(), sessionID)
	return endClaudeOptions(appendClaudeRelayAllowlist(arguments), prompt)
}

// claudeRestrictedOptions are the print-mode options every Claude reply turn
// uses: no built-in tools, no permission prompts, and stream-json output,
// which Claude accepts in print mode only together with --verbose.
func claudeRestrictedOptions() []string {
	return []string{"-p", "--permission-mode", "default", "--tools", "", "--permission-prompts", "none", "--output-format", "stream-json", "--verbose"}
}

// appendClaudeRelayAllowlist allowlists the five relay communication tools.
func appendClaudeRelayAllowlist(arguments []string) []string {
	for _, tool := range autonomousRelayTools {
		arguments = append(arguments, "--allowedTools", "mcp__agent-relay__"+tool)
	}
	return arguments
}

// endClaudeOptions ends the options so the prompt can never be read as one.
func endClaudeOptions(arguments []string, prompt string) []string {
	return append(arguments, "--", prompt)
}

// appendClaudeResumeArgument leaves new sessions unassigned and resumes saved transcripts.
func appendClaudeResumeArgument(arguments []string, sessionID string) []string {
	if sessionID == "" {
		return arguments
	}
	return append(arguments, "--resume", sessionID)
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
