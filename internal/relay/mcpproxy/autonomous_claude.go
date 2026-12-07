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
	arguments := []string{"-p", "--permission-mode", "default", "--tools", "", "--permission-prompts", "none", "--output-format", "stream-json", "--verbose"}
	arguments = appendClaudeResumeArgument(arguments, sessionID)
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
