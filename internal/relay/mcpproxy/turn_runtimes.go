// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import "app/internal/relay"

// turnRuntime (strategy) runs background turns with one client's CLI: the
// command that starts or resumes a turn, and how to read the thread ID the
// CLI reports. Each client registers its adapter in its own file; a new
// client (for example Kilo Code or Kimi Code) adds one such file.
type turnRuntime interface {
	// Command is the executable and arguments for one turn.
	Command(bridge autonomousBridge, prompt, workspace, sessionID string) (string, []string)
	// SessionID is the thread ID in one output line, or "".
	SessionID(line string) string
}

// turnRuntimes holds the registered runtimes by client.
var turnRuntimes = map[relay.AgentClient]turnRuntime{}

// registerTurnRuntime adds a client's runtime; called from init.
func registerTurnRuntime(client relay.AgentClient, runtime turnRuntime) {
	turnRuntimes[client] = runtime
}
