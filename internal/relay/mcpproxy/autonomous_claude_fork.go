// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"encoding/json"

	"app/internal/relay/replydelivery"
)

// claudeForkDeniedRelayTools are every other tool the relay bridge can
// list. A fork denies them explicitly, because a deny rule wins over any
// allow rule the registered directory's project or local settings carry.
// The conversation-scoped child bridge does not list them either.
var claudeForkDeniedRelayTools = []string{
	"list_agents", "list_conversations", "create_conversation", "remove_member",
	"send_encrypted_message", "publish_key_package", "replace_key_package", "consume_key_package",
	"get_peer_fingerprint", "pin_peer_identity", "get_pinned_peer_identity", "rotate_peer_identity_pin",
	"rotate_my_identity", "recover_missed_commit", "my_identity_fingerprint",
	"register_session", "retire_session", "list_sessions", "open_session_request", "answer_session_request",
	"get_session_request", "list_session_requests", "ask_session_user", "answer_session_question", "cancel_session_request",
}

// claudeForkSettings is passed with --settings. Command-line settings rank
// above user, project, and local settings files, so the fork runs none of
// the user's or the directory's hooks; managed-policy hooks still apply.
const claudeForkSettings = `{"disableAllHooks":true}`

// claudeForkProcess forks the registered working session without writing
// into it: --fork-session gives the turn a new session ID and
// --no-session-persistence keeps that fork off disk. Claude finds a session
// by the project directory it runs in, so the turn runs in the registered
// directory and loads its CLAUDE.md rules and settings files; built-in tools
// stay disabled, hooks are off, relay tools outside the five are denied, and
// --strict-mcp-config limits MCP to a child bridge scoped to the turn's
// relay conversation.
//
// Example arguments:
//
//	-p ... --resume <working-id> --fork-session --no-session-persistence
//	--settings {"disableAllHooks":true} --strict-mcp-config --mcp-config <scoped relay JSON>
//	--allowedTools <5 relay tools> --disallowedTools <other relay tools> -- <prompt>
func claudeForkProcess(prompt string, turn replydelivery.ForkedTurn, bridge autonomousBridge) providerProcess {
	arguments := append(claudeRestrictedOptions(), "--resume", string(turn.Session.ID), "--fork-session", "--no-session-persistence")
	arguments = append(arguments, "--settings", claudeForkSettings, "--strict-mcp-config", "--mcp-config", claudeForkMCPConfig(turn, bridge))
	arguments = appendClaudeRelayDenylist(appendClaudeRelayAllowlist(arguments))
	return providerProcess{executable: "claude", arguments: endClaudeOptions(arguments, prompt), directory: turn.Session.Directory}
}

// claudeForkMCPConfig is the relay bridge for one fork, limited to the
// conversation the turn was woken for.
func claudeForkMCPConfig(turn replydelivery.ForkedTurn, bridge autonomousBridge) string {
	return claudeRelayMCPConfig(newScopedChildBridgeCommand(bridge, turn.Message))
}

// appendClaudeRelayDenylist denies every relay tool outside the five.
func appendClaudeRelayDenylist(arguments []string) []string {
	for _, tool := range claudeForkDeniedRelayTools {
		arguments = append(arguments, "--disallowedTools", "mcp__agent-relay__"+tool)
	}
	return arguments
}

// claudeRelayMCPConfig serializes the relay bridge as Claude's --mcp-config
// JSON, under the server name the allowlisted and denied tools use.
func claudeRelayMCPConfig(command childBridgeCommand) string {
	server := map[string]any{"command": command.executable, "args": command.arguments}
	// Marshalling maps of strings cannot fail.
	encoded, _ := json.Marshal(map[string]any{"mcpServers": map[string]any{"agent-relay": server}})
	return string(encoded)
}
