// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import "app/internal/relay"

func init() { registerTurnRuntime(relay.ClientAntigravity, antigravityTurns{}) }

// antigravityTurns (adapter) runs background turns with the agy CLI.
type antigravityTurns struct{}

// Command is the agy command for one turn.
func (antigravityTurns) Command(bridge autonomousBridge, prompt, workspace, sessionID string) (string, []string) {
	return "agy", antigravityAutonomousArguments(prompt, sessionID)
}

// SessionID reads the thread ID agy reports.
func (antigravityTurns) SessionID(line string) string { return antigravitySessionID(line) }
