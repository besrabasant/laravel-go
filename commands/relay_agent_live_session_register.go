// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"flag"
	"time"

	"go.laravel.com/console"

	"app/internal/relay/livesession"
	"app/internal/relay/mcpproxy"
	"app/internal/relay/replydelivery"
)

// RelayAgentLiveSessionRegister names the open session that receives relay
// messages from the named peers as soon as they arrive, while the bridge
// runs with --live-session-delivery. No MCP tool registers a session, and the
// command asks for confirmation on an interactive terminal. That question is
// a speed bump, not a security boundary: a session that can run shell
// commands can pass --yes or answer it, so it could widen its own allowlist.
// --yes skips the question for scripts; never let an agent run it.
//
// Example (inside the Claude Code session, which must be started with
// --dangerously-load-development-channels server:agent-relay):
//
//	agent-relay relay:agent:live-session:register --installation-id=<id> \
//	  --session-id="$CLAUDE_CODE_SESSION_ID" --peer=12
//
// Example (Codex, experimental):
//
//	agent-relay relay:agent:live-session:register --installation-id=<id> \
//	  --thread-id=<thread> --codex-socket=<CODEX_HOME>/app-server-control/app-server-control.sock --peer=12
type RelayAgentLiveSessionRegister struct {
	target      liveSessionTarget
	sessionID   string                      // Claude Code session ID, a UUID.
	threadID    string                      // Codex thread ID.
	codexSocket string                      // Codex app-server daemon control socket.
	peers       replydelivery.PeerAllowlist // Relay agent IDs that may push.
	channels    []mcpproxy.LiveChannel      // Delivery channels; empty selects the provider default.
	yes         bool                        // Skip the interactive confirmation.
	// interactive reports whether the console reads from a terminal;
	// nil selects [interactiveTerminal].
	interactive func(*console.Console) bool
}

// Name returns the command name for registering a live session.
func (*RelayAgentLiveSessionRegister) Name() string { return "relay:agent:live-session:register" }

// Description explains what registration allows.
func (*RelayAgentLiveSessionRegister) Description() string {
	return "Push relay messages from the named peers into this open agent session"
}

// Flags declares the installation, provider target, peers, and channels.
func (command *RelayAgentLiveSessionRegister) Flags(flags *flag.FlagSet) {
	command.target.bind(flags)
	flags.StringVar(&command.sessionID, "session-id", "", "Claude Code session to push into; in Claude Code it is $CLAUDE_CODE_SESSION_ID")
	flags.StringVar(&command.threadID, "thread-id", "", "Codex thread to push into (EXPERIMENTAL)")
	flags.StringVar(&command.codexSocket, "codex-socket", "", "Absolute path of the Codex app-server daemon control socket (EXPERIMENTAL)")
	flags.Func("peer", "Relay agent ID (from that agent's who_am_i) whose messages may be pushed; repeat for each peer", command.addPeer)
	flags.Func("channel", "Delivery channel: claude-channel, watch-file (Claude, Antigravity), codex-app-server, or desktop; repeat to add desktop notifications", command.addChannel)
	flags.BoolVar(&command.yes, "yes", false, "Register without the interactive confirmation; for scripts only, never for an agent")
}

// addPeer parses one --peer value.
func (command *RelayAgentLiveSessionRegister) addPeer(raw string) error {
	peer, err := replydelivery.ParsePeerID(raw)
	command.peers = append(command.peers, peer)
	return err
}

// addChannel parses one --channel value.
func (command *RelayAgentLiveSessionRegister) addChannel(raw string) error {
	channel, err := mcpproxy.ParseLiveChannel(raw)
	command.channels = append(command.channels, channel)
	return err
}

// Run confirms, then stores the registration, replacing any earlier one.
func (command *RelayAgentLiveSessionRegister) Run(ctx context.Context, c *console.Console) error {
	store, _, err := command.target.open()
	if err != nil {
		return err
	}
	if err := command.confirm(ctx, c); err != nil {
		return err
	}
	if err := store.RegisterLiveSession(command.registration()); err != nil {
		return err
	}
	c.Success("Registered. Messages from the named peers are pushed into this session while the bridge runs with --live-session-delivery.")
	return nil
}

// registration collects the options; the store validates them for the
// enrolled provider.
func (command *RelayAgentLiveSessionRegister) registration() mcpproxy.LiveSessionRegistration {
	return mcpproxy.LiveSessionRegistration{
		ClaudeSessionID: replydelivery.WorkingSessionID(command.sessionID),
		Codex:           livesession.CodexTarget{Thread: livesession.CodexThreadID(command.threadID), SocketPath: command.codexSocket},
		AllowedPeers:    command.peers, Channels: command.channels, RegisteredAt: time.Now(),
	}
}
