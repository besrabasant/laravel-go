// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"flag"
	"time"

	"go.laravel.com/console"

	"app/internal/relay/replydelivery"
)

// RelayAgentWorkingSessionRegister lets background relay replies fork the
// user's working session, for named peers only. Only the user can run it:
// no MCP tool registers a session, so a model cannot opt itself in.
//
// Example:
//
//	agent-relay relay:agent:working-session:register --installation-id=<id> \
//	  --session-id="$CLAUDE_CODE_SESSION_ID" --directory="$PWD" --peer=12 --peer=15
type RelayAgentWorkingSessionRegister struct {
	target    workingSessionTarget
	sessionID string                      // Provider session to fork, a UUID.
	directory string                      // Absolute directory the session runs in.
	peers     replydelivery.PeerAllowlist // Relay agent IDs a fork may answer.
}

// Name returns the command name for registering a working session.
func (*RelayAgentWorkingSessionRegister) Name() string {
	return "relay:agent:working-session:register"
}

// Description explains what registration allows.
func (*RelayAgentWorkingSessionRegister) Description() string {
	return "Let relay replies to the named peers fork this Claude Code session"
}

// Flags declares the installation, session, directory, and repeatable peers.
func (command *RelayAgentWorkingSessionRegister) Flags(flags *flag.FlagSet) {
	command.target.bind(flags)
	flags.StringVar(&command.sessionID, "session-id", "", "Session to fork; in Claude Code it is $CLAUDE_CODE_SESSION_ID")
	flags.StringVar(&command.directory, "directory", "", "Absolute directory the session runs in")
	flags.Func("peer", "Relay agent ID (from that agent's who_am_i) whose messages may be answered from the session; repeat for each peer", command.addPeer)
}

// addPeer parses one --peer value.
func (command *RelayAgentWorkingSessionRegister) addPeer(raw string) error {
	peer, err := replydelivery.ParsePeerID(raw)
	command.peers = append(command.peers, peer)
	return err
}

// Run validates the session and stores the registration, replacing any earlier one.
func (command *RelayAgentWorkingSessionRegister) Run(_ context.Context, c *console.Console) error {
	store, err := command.target.openForking()
	if err != nil {
		return err
	}
	id, err := replydelivery.ParseWorkingSessionID(command.sessionID)
	if err != nil {
		return err
	}
	session := replydelivery.WorkingSession{ID: id, Directory: command.directory, AllowedPeers: command.peers, RegisteredAt: time.Now()}
	if err := store.RegisterWorkingSession(session); err != nil {
		return err
	}
	c.Success("Registered. Replies to the named peers fork this session while the bridge runs with --reply-from-working-session.")
	return nil
}
