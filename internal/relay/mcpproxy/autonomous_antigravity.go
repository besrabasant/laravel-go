// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import "encoding/json"

// antigravityAutonomousArguments creates or resumes one local relay conversation.
func antigravityAutonomousArguments(prompt, sessionID string) []string {
	arguments := []string{"--prompt", prompt, "--mode", "plan", "--sandbox", "--output-format", "json", "--settings", antigravityRuntimeSettings}
	if sessionID != "" {
		arguments = append(arguments, "--conversation", sessionID)
	}
	return arguments
}

// antigravitySessionID extracts the persistent conversation key from its JSON result.
func antigravitySessionID(line string) string {
	var result struct {
		ConversationID string `json:"conversation_id"`
	}
	if json.Unmarshal([]byte(normalizeProviderOutput(line)), &result) != nil {
		return ""
	}
	return result.ConversationID
}
