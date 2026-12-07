// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build unix

package livesession

import (
	"errors"
	"testing"

	"app/internal/relay/replydelivery"
)

// bypassLaunches are command lines that let the session run tools without
// asking; each also has channels on, so only the bypass can refuse them.
var bypassLaunches = [][]string{
	{"claude", developmentChannelsFlag, "--dangerously-skip-permissions"},
	{"claude", developmentChannelsFlag, "--allow-dangerously-skip-permissions"},
	{"claude", developmentChannelsFlag, "--permission-mode", "bypassPermissions"},
	{"claude", "--permission-mode=bypassPermissions", developmentChannelsFlag + "=server:agent-relay"},
}

// TestLaunchFlagsAreParsed reads both flags in each spelling and leaves a
// normal permission mode protected.
func TestLaunchFlagsAreParsed(t *testing.T) {
	for _, arguments := range bypassLaunches {
		if launch := parseClaudeLaunch(arguments); !launch.DevelopmentChannels || !launch.SkipsApprovals {
			t.Errorf("%v parsed as %+v", arguments, launch)
		}
	}
	normal := parseClaudeLaunch([]string{"claude", developmentChannelsFlag, "--permission-mode", "acceptEdits", "--permission-mode"})
	if !normal.DevelopmentChannels || normal.SkipsApprovals {
		t.Fatalf("normal launch parsed as %+v", normal)
	}
}

// scriptedLaunch is a [ClaudeLaunchCheck] with a fixed answer.
type scriptedLaunch ClaudeLaunch

// Launch returns the scripted answer.
func (launch scriptedLaunch) Launch(int) (ClaudeLaunch, error) { return ClaudeLaunch(launch), nil }

// TestRouterRefusesASessionWithoutApprovals never forwards into a session
// that runs tools unasked.
func TestRouterRefusesASessionWithoutApprovals(t *testing.T) {
	path, session := serveListener(t)
	launch := scriptedLaunch{DevelopmentChannels: true, SkipsApprovals: true}
	router := NewClaudeSessionRouter(fixedLocator{sessionID: "registered", pid: 4242}, launch, "registered", path, OwnerOnlySocket{})
	if _, err := router.Offer(t.Context(), sampleLiveMessage); !errors.Is(err, replydelivery.ErrLiveSessionUnprotected) {
		t.Fatalf("offer into an unprotected session = %v", err)
	}
	if len(session.offers) != 0 {
		t.Fatal("an unprotected session received the message")
	}
}

// TestParseClaudeLaunchSeesPrintMode marks one-shot print processes, which
// must never be registered as the user's session.
func TestParseClaudeLaunchSeesPrintMode(t *testing.T) {
	for _, arguments := range [][]string{{"claude", "-p", "hi"}, {"claude", "--print"}, {"claude", "--print=text"}} {
		if !parseClaudeLaunch(arguments).PrintMode {
			t.Errorf("%v not seen as print mode", arguments)
		}
	}
	if parseClaudeLaunch([]string{"claude", "--permission-mode", "plan"}).PrintMode {
		t.Error("interactive launch seen as print mode")
	}
}
