// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"testing"

	"app/internal/relay"
	"app/internal/relay/replydelivery"
)

// workingSessionPortCases lists which working-session ports each bridge
// configuration must receive.
var workingSessionPortCases = []struct {
	bridge                 autonomousBridge
	wantSessions, wantFork bool
}{
	{autonomousBridge{client: relay.ClientClaude}, false, false},
	{autonomousBridge{client: relay.ClientClaude, replyFromWorkingSession: true}, true, true},
	{autonomousBridge{client: relay.ClientCodex, replyFromWorkingSession: true}, true, false},
	{autonomousBridge{client: relay.ClientAntigravity, replyFromWorkingSession: true}, true, false},
}

// TestWorkingSessionPortsFollowOptInAndProvider keeps the default delivery
// unchanged and gives only Claude, the one locked-down forking provider, a
// forker.
func TestWorkingSessionPortsFollowOptInAndProvider(t *testing.T) {
	files := newAutonomousWatcherFiles(t.TempDir(), "install-1")
	for _, test := range workingSessionPortCases {
		ports := withWorkingSessionPorts(replydelivery.ReplyDeliveryPorts{}, test.bridge, files)
		if (ports.WorkingSessions != nil) != test.wantSessions || (ports.Forker != nil) != test.wantFork {
			t.Errorf("%s (enabled %v): sessions %v, forker %v", test.bridge.client, test.bridge.replyFromWorkingSession, ports.WorkingSessions != nil, ports.Forker != nil)
		}
	}
}
