// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import "app/internal/relay"

func init() { registerTurnRuntime(relay.ClientCodex, codexTurns{}) }

// codexTurns (adapter) runs background turns with the codex CLI.
type codexTurns struct{}

// Command is the codex command for one turn.
func (codexTurns) Command(bridge autonomousBridge, prompt, workspace, sessionID string) (string, []string) {
	return "codex", codexAutonomousArguments(prompt, workspace, bridge, sessionID)
}

// SessionID reads the thread ID codex reports.
func (codexTurns) SessionID(line string) string { return codexSessionID(line) }
