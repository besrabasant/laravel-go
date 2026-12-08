// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import "fmt"

// claudeFullTurn runs a full turn with `claude -p` in the working directory,
// which loads the project's CLAUDE.md rules and settings. --permission-mode
// default keeps the user's allow and deny rules in force even when their
// default mode would skip permission checks; anything not allowed is
// refused, never prompted. MCP comes from a generated owner-only file passed
// with --strict-mcp-config: the user's and the project's local-scope
// servers, with agent-relay replaced by the scoped child bridge.
//
// Example arguments:
//
//	-p --output-format stream-json --verbose --permission-mode default [--resume <id>]
//	--strict-mcp-config --mcp-config <scratch.json> --allowedTools <5 relay tools>
//	--disallowedTools <other relay tools> -- <prompt>
type claudeFullTurn struct {
	userConfig string // Path of ~/.claude.json.
}

// process writes the turn's MCP configuration and builds the command.
func (strategy claudeFullTurn) process(request fullTurnRequest) (providerProcess, error) {
	config, err := claudeFullMCPConfig(strategy.userConfig, request.directory, request.relay)
	if err != nil {
		return providerProcess{}, err
	}
	if err := writeOwnerOnlyFile(request.scratch, config); err != nil {
		return providerProcess{}, fmt.Errorf("write full-turn MCP configuration: %w", err)
	}
	return providerProcess{executable: "claude", arguments: claudeFullArguments(request), directory: request.directory}, nil
}

// claudeFullArguments is the Claude command line of a full turn.
func claudeFullArguments(request fullTurnRequest) []string {
	arguments := []string{"-p", "--output-format", "stream-json", "--verbose", "--permission-mode", "default"}
	arguments = appendClaudeResumeArgument(arguments, request.sessionID)
	arguments = append(arguments, "--strict-mcp-config", "--mcp-config", request.scratch)
	arguments = appendClaudeRelayDenylist(appendClaudeRelayAllowlist(arguments))
	return endClaudeOptions(arguments, request.prompt)
}
