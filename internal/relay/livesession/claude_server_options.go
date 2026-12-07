// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import "github.com/modelcontextprotocol/go-sdk/mcp"

// ClaudeChannelCapability is the experimental server capability that makes
// Claude Code listen for [ClaudeChannelMethod] notifications.
const ClaudeChannelCapability = "claude/channel"

// claudeChannelProtocolVersions are the MCP revisions a channel-enabled bridge
// negotiates: 2025-11-25 and older. The 2026-07-28 revision removes the
// initialize handshake Claude's channel support relies on, so it is excluded.
var claudeChannelProtocolVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

// WithClaudeChannel returns options that declare the channel capability and
// pin the protocol versions. Setting Capabilities replaces the SDK default
// ({"logging":{}}), so logging is declared explicitly; the tools capability
// is still inferred from the registered tools. Never add
// "claude/channel/permission": peers must not answer permission prompts.
//
// Example:
//
//	options := livesession.WithClaudeChannel(mcp.ServerOptions{Instructions: text})
//	server := mcp.NewServer(implementation, &options)
func WithClaudeChannel(options mcp.ServerOptions) mcp.ServerOptions {
	options.Capabilities = &mcp.ServerCapabilities{
		Logging:      &mcp.LoggingCapabilities{},
		Experimental: map[string]any{ClaudeChannelCapability: map[string]any{}},
	}
	options.SupportedProtocolVersions = claudeChannelProtocolVersions
	return options
}
