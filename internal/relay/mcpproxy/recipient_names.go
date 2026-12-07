// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// recipientNames lists the agent names of the conversation's other MLS
// group members, from the local roster. It returns nil when the roster or
// this agent's own name cannot be read, so the transcript names "the other
// agent" instead.
func recipientNames(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, conversationID int64) []string {
	members, err := crypto.GroupMembers(ctx, conversationID)
	if err != nil {
		return nil
	}
	self, err := authenticatedAgentName(ctx, remote)
	if err != nil {
		return nil
	}
	return otherMemberNames(members, self)
}

// otherMemberNames keeps each named member that is not self.
//
// Example: (["claude:me", "codex:alice"], "me") gives ["alice"].
func otherMemberNames(members []string, self string) []string {
	var names []string
	for _, member := range members {
		if name := credentialName(member); name != "" && name != self {
			names = append(names, name)
		}
	}
	return names
}
