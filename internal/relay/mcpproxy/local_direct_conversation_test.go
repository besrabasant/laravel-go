// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"errors"
	"testing"
)

// fakeGroupRoster scripts the local MLS helper's roster and pin answers.
type fakeGroupRoster struct {
	members   []string
	pinName   string
	pinKey    string // Current pinned fingerprint.
	rosterErr error
	pinErr    error
}

// GroupMembers returns the scripted roster.
func (roster fakeGroupRoster) GroupMembers(context.Context, int64) ([]string, error) {
	return roster.members, roster.rosterErr
}

// PinnedPeerIdentity returns the scripted pin for any agent.
func (roster fakeGroupRoster) PinnedPeerIdentity(_ context.Context, agentID int64) (PinnedPeerIdentity, error) {
	return PinnedPeerIdentity{AgentID: agentID, AgentName: roster.pinName, CurrentFingerprint: roster.pinKey}, roster.pinErr
}

// directRosterCases are local rosters checked for installation "claude:me"
// and a sender pinned as "alice".
var directRosterCases = map[string]struct {
	members []string
	want    bool
}{
	"direct":            {[]string{"codex:alice", "claude:me"}, true},
	"three members":     {[]string{"claude:me", "codex:alice", "codex:bob"}, false},
	"other peer":        {[]string{"claude:me", "codex:bob"}, false},
	"self missing":      {[]string{"codex:alice", "codex:bob"}, false},
	"self twice":        {[]string{"claude:me", "claude:me"}, false},
	"unknown client":    {[]string{"claude:me", "robot:alice"}, false},
	"name without type": {[]string{"claude:me", "alice"}, false},
}

// TestDirectConversationNeedsExactlySelfAndPinnedPeer accepts only a
// two-member group of this installation and the sender's pinned name.
func TestDirectConversationNeedsExactlySelfAndPinnedPeer(t *testing.T) {
	for name, test := range directRosterCases {
		check := newLocalDirectConversation(fakeGroupRoster{members: test.members, pinName: "alice"}, "claude:me")
		if direct, err := check.IsDirectWith(t.Context(), 9, 12); err != nil || direct != test.want {
			t.Errorf("%s: direct = %v, %v; want %v", name, direct, err, test.want)
		}
	}
}

// TestDirectConversationFailsClosedOnLookupErrors never reports "direct"
// when the roster or the peer pin cannot be read.
func TestDirectConversationFailsClosedOnLookupErrors(t *testing.T) {
	direct := []string{"claude:me", "codex:alice"}
	for _, roster := range []fakeGroupRoster{
		{members: direct, pinName: "alice", rosterErr: errors.New("group not found")},
		{members: direct, pinName: "alice", pinErr: errors.New("peer is not pinned")},
	} {
		if ok, err := newLocalDirectConversation(roster, "claude:me").IsDirectWith(t.Context(), 9, 12); ok || err == nil {
			t.Errorf("roster %+v: direct = %v, %v", roster, ok, err)
		}
	}
}

// TestDecodeGroupMembersRejectsMalformedRosters fails closed on helper output
// that is not a non-empty list of identities.
func TestDecodeGroupMembersRejectsMalformedRosters(t *testing.T) {
	for _, output := range []string{`{}`, `{"members":[]}`, `{"members":["claude:me"," "]}`, `not json`} {
		if _, err := decodeGroupMembers([]byte(output)); err == nil {
			t.Errorf("accepted %s", output)
		}
	}
	if members, err := decodeGroupMembers([]byte(`{"members":["claude:me","codex:alice"]}`)); err != nil || len(members) != 2 {
		t.Fatalf("members = %v, %v", members, err)
	}
}
