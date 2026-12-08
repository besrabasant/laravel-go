// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"errors"
	"testing"

	"app/internal/relay/livesession"
	"app/internal/relay/providersession"
)

// fixedSession is a registry that names one session for every process.
type fixedSession struct{}

// SessionOfProcess returns the same valid session.
func (fixedSession) SessionOfProcess(int) (providersession.SessionID, error) {
	return "3f1c2a4e-1111-4222-8333-944455556666", nil
}

// fixedLaunch reports the same launch for every process.
type fixedLaunch livesession.ClaudeLaunch

// Launch returns the scripted launch.
func (launch fixedLaunch) Launch(int) (livesession.ClaudeLaunch, error) {
	return livesession.ClaudeLaunch(launch), nil
}

// TestClaudeLocatorRefusesAPrintModeParent never registers the session of
// a claude -p process, even with a registry entry.
func TestClaudeLocatorRefusesAPrintModeParent(t *testing.T) {
	printing := claudeParentSession{registry: fixedSession{}, launch: fixedLaunch{PrintMode: true}, parentPID: 100}
	if _, err := printing.LocateOwnSession(t.Context()); !errors.Is(err, errClaudePrintMode) {
		t.Fatalf("print-mode parent: %v", err)
	}
	interactive := claudeParentSession{registry: fixedSession{}, launch: fixedLaunch{}, parentPID: 100}
	if own, err := interactive.LocateOwnSession(t.Context()); err != nil || own.ClaudeSessionID == "" {
		t.Fatalf("interactive parent: %+v, %v", own, err)
	}
}

// TestClaudeLocatorPicksTheWatchFileWithoutChannels registers the offer
// file for a session started without development channels, and the channel
// push for one started with them.
func TestClaudeLocatorPicksTheWatchFileWithoutChannels(t *testing.T) {
	plain := claudeParentSession{registry: fixedSession{}, launch: fixedLaunch{}, parentPID: 100}
	if own, _ := plain.LocateOwnSession(t.Context()); len(own.Channels) != 1 || own.Channels[0] != LiveChannelWatch {
		t.Fatalf("plain session channels = %v", own.Channels)
	}
	channels := claudeParentSession{registry: fixedSession{}, launch: fixedLaunch{DevelopmentChannels: true}, parentPID: 100}
	if own, _ := channels.LocateOwnSession(t.Context()); len(own.Channels) != 1 || own.Channels[0] != LiveChannelClaude {
		t.Fatalf("channel session channels = %v", own.Channels)
	}
}
