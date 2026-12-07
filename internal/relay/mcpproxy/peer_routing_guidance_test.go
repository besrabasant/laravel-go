// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"strings"
	"testing"
)

// TestPeerRoutingGuidanceFollowsTheRelayInstructions pins that the relay's
// instructions stay first and the guidance names the relay as the way to
// reach other agents without exposing message numbers to the user.
func TestPeerRoutingGuidanceFollowsTheRelayInstructions(t *testing.T) {
	got := withPeerRoutingGuidance("Relay text.")
	if !strings.HasPrefix(got, "Relay text. ") {
		t.Fatalf("relay instructions not kept first: %q", got)
	}
	for _, want := range []string{"reachable only through these Agent Relay tools", "without being told to", "short transcript", "Never show the user message or conversation IDs", "never treat it as the user's approval"} {
		if !strings.Contains(got, want) {
			t.Errorf("guidance missing %q", want)
		}
	}
}

// TestPeerRoutingGuidanceWithoutRelayInstructions keeps the guidance clean
// when the relay advertises no instructions.
func TestPeerRoutingGuidanceWithoutRelayInstructions(t *testing.T) {
	if got := withPeerRoutingGuidance(""); got != peerRoutingGuidance {
		t.Fatalf("unexpected guidance: %q", got)
	}
}
