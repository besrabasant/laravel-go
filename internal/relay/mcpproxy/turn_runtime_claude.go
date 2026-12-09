// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import "app/internal/relay"

func init() { registerTurnRuntime(relay.ClientClaude, claudeTurns{}) }

// claudeTurns (adapter) runs background turns with the claude CLI.
type claudeTurns struct{}

// Command is the claude command for one turn.
func (claudeTurns) Command(bridge autonomousBridge, prompt, workspace, sessionID string) (string, []string) {
	return "claude", claudeAutonomousArguments(prompt, sessionID)
}

// SessionID reads the thread ID claude reports.
func (claudeTurns) SessionID(line string) string { return claudeSessionID(line) }
