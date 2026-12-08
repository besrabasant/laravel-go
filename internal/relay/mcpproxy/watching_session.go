// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"os"

	"app/internal/relay/providersession"
)

// WatchingClaudeSessionKey returns "claude:<session-id>" for the Claude Code
// session a watch command runs under (Claude Code starts it through a shell,
// so the session is found among its ancestors), or "" when there is none.
func WatchingClaudeSessionKey() string {
	directory, err := providersession.ClaudeSessionRegistryDirectory()
	if err != nil {
		return ""
	}
	probe := providersession.NewClaudeSessionRegistryProbe(directory)
	current := os.Getppid()
	for range maxUpgradeChain {
		if session, err := probe.SessionOfProcess(current); err == nil && session != "" {
			return "claude:" + string(session)
		}
		parent, err := parentOf(current)
		if err != nil || parent <= 1 {
			return ""
		}
		current = parent
	}
	return ""
}
