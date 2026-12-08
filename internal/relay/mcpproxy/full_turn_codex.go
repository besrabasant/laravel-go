// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

// codexFullTurn runs a full turn with `codex exec` in the working directory
// and the user's own Codex configuration (no --ignore-user-config, no
// lockdown flags), so the agent has its normal tools, sandbox, and approval
// policy. Only the agent-relay MCP server is overridden with -c: it becomes
// the scoped child bridge, limited to the five relay tools and approved
// without a prompt.
//
// Codex starts MCP servers with a minimal environment, so the
// autonomous-child marker the scoped bridge requires is set on the server
// entry itself; without it the bridge refuses --only-conversation and the
// turn has no relay tools.
//
// Example arguments:
//
//	exec --cd /home/me/project --skip-git-repo-check --json
//	-c mcp_servers.agent-relay.command="..." -c mcp_servers.agent-relay.args=[...,"--only-conversation=9","--only-peer=12"]
//	-c mcp_servers.agent-relay.enabled=true -c mcp_servers.agent-relay.enabled_tools=[...] ... [resume <id>] <prompt>
type codexFullTurn struct{}

// process builds the Codex command.
func (codexFullTurn) process(request fullTurnRequest) (providerProcess, error) {
	arguments := []string{"exec", "--cd", request.directory, "--skip-git-repo-check", "--json"}
	arguments = appendCodexRelayToolPolicy(appendCodexRelayCommand(arguments, request.relay))
	arguments = append(arguments, "-c", codexChildMarkerEnvironment)
	arguments = appendCodexResumeCommand(arguments, request.sessionID)
	arguments = append(arguments, codexPromptArguments(request.prompt, request.sessionID)...)
	return providerProcess{executable: "codex", arguments: arguments, directory: request.directory}, nil
}

// codexChildMarkerEnvironment gives the scoped relay server the
// autonomous-child marker through Codex's own MCP env setting.
const codexChildMarkerEnvironment = "mcp_servers.agent-relay.env={" + autonomousChildEnvironment + `="1"}`
