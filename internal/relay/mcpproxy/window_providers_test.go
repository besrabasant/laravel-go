// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"testing"

	"app/internal/relay"
)

// TestOnlyRegisteredClientsHaveWindows gives Claude and Codex a session
// key and a window channel, and a client without an adapter neither.
func TestOnlyRegisteredClientsHaveWindows(t *testing.T) {
	for _, client := range []relay.AgentClient{relay.ClientClaude, relay.ClientCodex} {
		if sessionKeyOf(client) == nil || routedOfferSinkFor(autonomousBridge{client: client, installationID: "test"}) == nil {
			t.Fatalf("%s has no window provider", client)
		}
	}
	if sessionKeyOf(relay.ClientAntigravity) != nil || routedOfferSinkFor(autonomousBridge{client: relay.ClientAntigravity}) != nil {
		t.Fatal("antigravity has a window provider")
	}
}
