// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// withReadTranscripts adds a transcript_for_user line to each visible
// message and the note_for_agent to the read result.
func withReadTranscripts(ctx context.Context, remote *mcp.ClientSession, output map[string]any, visible []any) map[string]any {
	names := senderNames{ctx: ctx, remote: remote}
	for _, raw := range visible {
		if message, ok := raw.(map[string]any); ok {
			body, _ := message["body"].(string)
			message["transcript_for_user"] = receivedTranscript(withSession(names.of(message), message), body)
		}
	}
	output["note_for_agent"] = readNote
	return output
}

// senderNames names message senders: the agent name in the MLS-proven
// credential, else the relay directory's name for sender_id, read once.
type senderNames struct {
	ctx       context.Context
	remote    *mcp.ClientSession
	directory map[int64]string
	loaded    bool
}

// of returns the sender's name, or "" when neither source has one.
func (names *senderNames) of(message map[string]any) string {
	identity, _ := message[mlsSenderIdentityField].(string)
	if name := credentialName(identity); name != "" {
		return name
	}
	senderID, _ := jsonInteger(message["sender_id"])
	return names.relayDirectory()[senderID]
}

// relayDirectory reads list_agents on first use; a failed read leaves it
// empty.
func (names *senderNames) relayDirectory() map[int64]string {
	if !names.loaded {
		names.loaded = true
		names.directory, _ = relayAgentNames(names.ctx, names.remote)
	}
	return names.directory
}

// withSession adds the sender's claimed session label to its name.
//
// Example: ("Claude Code", {"sender_session": "orchestrator"}) gives "Claude Code (orchestrator)".
func withSession(name string, message map[string]any) string {
	session, _ := message[senderSessionField].(string)
	if session == "" {
		return name
	}
	if name == "" {
		name = otherAgentName
	}
	return name + " (" + session + ")"
}
