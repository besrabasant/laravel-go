// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import "encoding/json"

// antigravityFullTurn runs a full turn with `agy --prompt` in the working
// directory, without plan mode or the sandbox, so the agent has its normal
// tools. agy has no option that replaces a configured MCP server, so the
// turn uses the user's own agent-relay entry; --settings denies every relay
// tool outside the five, and the bridge refuses to start a watcher because
// the turn carries the autonomous-child marker. The conversation scope of
// the other providers is therefore not enforced for Antigravity (see
// docs/security.md, residual risks).
type antigravityFullTurn struct{}

// process builds the agy command.
func (antigravityFullTurn) process(request fullTurnRequest) (providerProcess, error) {
	arguments := []string{"--prompt", request.prompt, "--output-format", "json", "--settings", antigravityFullSettings()}
	if request.sessionID != "" {
		arguments = append(arguments, "--conversation", request.sessionID)
	}
	return providerProcess{executable: "agy", arguments: arguments, directory: request.directory}, nil
}

// antigravityFullSettings denies the relay tools a reply never needs.
//
// Example: {"permissions":{"deny":["mcp(agent-relay/list_agents)",...]}}
func antigravityFullSettings() string {
	denied := make([]string, len(claudeForkDeniedRelayTools))
	for index, tool := range claudeForkDeniedRelayTools {
		denied[index] = "mcp(agent-relay/" + tool + ")"
	}
	// Marshalling string slices cannot fail.
	encoded, _ := json.Marshal(map[string]any{"permissions": map[string]any{"deny": denied}})
	return string(encoded)
}
