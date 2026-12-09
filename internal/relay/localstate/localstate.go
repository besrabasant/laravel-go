// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Package localstate decides which local encryption state an installation
// holds for conversations and peers that no longer exist on its relay. That
// happens when the relay's database is replaced: the new one reuses
// conversation and agent numbers, and state kept for the old numbers stops
// new conversations from working.
package localstate

import "strings"

// Conversation is the state held locally for one conversation number.
type Conversation struct {
	ID int64 `json:"conversation_id"`
	// Members are the group's member names; nil when there is no group.
	Members []string `json:"members"`
}

// Pin is a peer identity pinned locally for an agent number.
type Pin struct {
	AgentID   int64  `json:"agent_id"`
	AgentName string `json:"agent_name"`
}

// Local is everything an installation holds per conversation and peer.
type Local struct {
	Conversations []Conversation `json:"conversations"`
	Pins          []Pin          `json:"pins"`
}

// Relay is what the relay says now: this agent's MLS identity
// ("<client>:<relay name>"), every agent's relay name by number, and the
// conversations this agent belongs to.
type Relay struct {
	SelfIdentity  string
	Agents        map[int64]string
	Conversations map[int64]bool
}

// Stale lists the conversation and agent numbers whose local state belongs
// to another relay database.
type Stale struct {
	Conversations []int64
	Pins          []int64
}

// Empty reports whether nothing is stale.
func (stale Stale) Empty() bool { return len(stale.Conversations) == 0 && len(stale.Pins) == 0 }

// Find compares local state with the relay. A conversation is stale when
// the relay does not list it for this agent, or when its group's members
// are not this agent plus agents the relay knows by those names. A pin is
// stale when its number now belongs to an agent with another name, or to
// no agent.
func Find(local Local, relay Relay) Stale {
	var stale Stale
	for _, conversation := range local.Conversations {
		if !relay.Conversations[conversation.ID] || !rosterMatches(conversation.Members, relay) {
			stale.Conversations = append(stale.Conversations, conversation.ID)
		}
	}
	for _, pin := range local.Pins {
		if name, known := relay.Agents[pin.AgentID]; !known || name != pin.AgentName {
			stale.Pins = append(stale.Pins, pin.AgentID)
		}
	}
	return stale
}

// rosterMatches accepts no group, or a group that includes this agent and
// only identities naming agents the relay knows. A member identity is
// "<client>:<relay name>".
func rosterMatches(members []string, relay Relay) bool {
	if members == nil {
		return true
	}
	known := make(map[string]bool, len(relay.Agents))
	for _, name := range relay.Agents {
		known[name] = true
	}
	includesSelf := false
	for _, member := range members {
		if _, name, found := strings.Cut(member, ":"); !found || !known[name] {
			return false
		}
		includesSelf = includesSelf || member == relay.SelfIdentity
	}
	return includesSelf
}
