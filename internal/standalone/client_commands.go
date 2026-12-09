// SPDX-License-Identifier: MIT
// Version: 1.0.0

package standalone

import "strings"

// clientPrefix starts every agent-side command name.
const clientPrefix = "relay:agent:"

// serverAgentCommands are relay:agent: commands that manage agents in the
// relay's own database, so they belong to a relay deployment, not to an
// agent host.
var serverAgentCommands = map[string]bool{
	"relay:agent:create":       true,
	"relay:agent:tokens":       true,
	"relay:agent:issue-token":  true,
	"relay:agent:revoke-token": true,
}

// ClientCommand reports whether args run an agent-side command (the MCP
// bridge, watchers, status and setup). These run in whatever folder the agent
// was opened in, so a .env there belongs to that project, never to the relay.
func ClientCommand(args []string) bool {
	if len(args) == 0 || !strings.HasPrefix(args[0], clientPrefix) {
		return false
	}
	return !serverAgentCommands[args[0]]
}
