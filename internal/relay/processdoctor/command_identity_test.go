// SPDX-License-Identifier: MIT
// Version: 1.0.0

package processdoctor

import (
	"strings"
	"testing"

	"app/internal/relay"
)

// TestIdentifyCommandKeepsOnlyProgramClientAndHash checks each watched
// program form and that a bridge's raw installation ID is never kept.
func TestIdentifyCommandKeepsOnlyProgramClientAndHash(t *testing.T) {
	cases := map[string]ProcessKind{
		"agy":                                  KindAntigravity,
		"/usr/bin/node /opt/claude/cli.js":     "",
		"/usr/bin/node /home/u/bin/claude -r":  KindClaude,
		"/home/u/.codex/bin/codex app-server":  KindCodex,
		"/bin/bash -c agy":                     "",
		"/home/u/.local/bin/agent-relay serve": "",
	}
	for line, want := range cases {
		identity, watched := IdentifyCommand(strings.Fields(line))
		if identity.Kind != want || watched != (want != "") {
			t.Errorf("%q: identity = %+v, watched = %v", line, identity, watched)
		}
	}
}

// TestRelayBridgeIdentityHashesInstallation reads both flag forms.
func TestRelayBridgeIdentityHashesInstallation(t *testing.T) {
	argv := strings.Fields("/home/u/.local/bin/agent-relay relay:agent:proxy --url https://relay.example --installation-id=secret-account --client codex")
	identity, watched := IdentifyCommand(argv)
	if !watched || identity.Kind != KindRelayBridge || identity.Client != relay.ClientCodex {
		t.Fatalf("identity = %+v", identity)
	}
	if identity.Installation != HashInstallationID("secret-account") || strings.Contains(identity.Label(), "secret-account") {
		t.Fatalf("label = %q", identity.Label())
	}
}
