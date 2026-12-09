// SPDX-License-Identifier: MIT
// Version: 1.0.0

package localstate

import (
	"slices"
	"testing"
)

// relayAfterSwitch is a relay whose database was replaced: the agent
// numbers were handed out again in another order, under new names.
func relayAfterSwitch() Relay {
	return Relay{
		SelfIdentity:  "claude:Claude Code on host",
		Agents:        map[int64]string{1: "Claude Code on host", 2: "Codex on host", 3: "Antigravity on host"},
		Conversations: map[int64]bool{1: true},
	}
}

// TestStateFromAnOldRelayDatabaseIsStale flags a reused conversation number
// whose group holds the old agents, conversations the relay no longer has,
// and pins whose numbers now belong to other agents.
func TestStateFromAnOldRelayDatabaseIsStale(t *testing.T) {
	local := Local{
		Conversations: []Conversation{
			{ID: 1, Members: []string{"codex:Codex", "antigravity:Antigravity"}},
			{ID: 5, Members: []string{"claude:Claude Code", "codex:Codex"}},
		},
		Pins: []Pin{{AgentID: 1, AgentName: "Codex"}, {AgentID: 3, AgentName: "Antigravity on host"}},
	}
	stale := Find(local, relayAfterSwitch())
	if !slices.Equal(stale.Conversations, []int64{1, 5}) || !slices.Equal(stale.Pins, []int64{1}) {
		t.Fatalf("stale = %+v", stale)
	}
}

// TestCurrentStateIsKept keeps a group of current agents that includes this
// agent, a conversation still waiting for its group, and correct pins.
func TestCurrentStateIsKept(t *testing.T) {
	local := Local{
		Conversations: []Conversation{{ID: 1, Members: []string{"claude:Claude Code on host", "codex:Codex on host"}}},
		Pins:          []Pin{{AgentID: 2, AgentName: "Codex on host"}},
	}
	if stale := Find(local, relayAfterSwitch()); !stale.Empty() {
		t.Fatalf("stale = %+v", stale)
	}
	waiting := Local{Conversations: []Conversation{{ID: 1}}}
	if stale := Find(waiting, relayAfterSwitch()); !stale.Empty() {
		t.Fatalf("a conversation without a group yet is current: %+v", stale)
	}
}
