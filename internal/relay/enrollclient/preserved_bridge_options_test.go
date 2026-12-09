// SPDX-License-Identifier: MIT
// Version: 1.0.0

package enrollclient

import (
	"path/filepath"
	"slices"
	"testing"
)

// TestHandAddedOptionsKeepEverythingEnrollmentDoesNotSet drops the options
// enrollment writes, with values in both forms, and keeps the rest.
func TestHandAddedOptionsKeepEverythingEnrollmentDoesNotSet(t *testing.T) {
	arguments := []string{"relay:agent:proxy", "--url", "https://relay.example", "--installation-id=old", "--client", "codex",
		"--live-session-delivery", "--live-session-peer", "12", "--reply-from-working-session", "--allow-experimental-pq-mls", "--channel=desktop"}
	want := []string{"--live-session-delivery", "--live-session-peer", "12", "--reply-from-working-session", "--channel=desktop"}
	if got := handAddedOptions(arguments); !slices.Equal(got, want) {
		t.Fatalf("kept %v, want %v", got, want)
	}
}

// TestReenrollingCodexKeepsHandAddedFlags rewrites an entry that carried
// hand-added options and checks they survive once, beside the new ones.
func TestReenrollingCodexKeepsHandAddedFlags(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".codex", "config.toml")
	writeTestFile(t, path, "[mcp_servers.agent-relay]\ncommand = \"/opt/agent-relay\"\nargs = [\"relay:agent:proxy\", \"--url\", \"https://old.example\", \"--live-session-peer=12\", \"--reply-from-working-session\"]\n")
	installCodexTestClient(t)
	arguments := codexEntry(path).Args
	for _, want := range []string{"--live-session-peer=12", "--reply-from-working-session", "--installation-id=install-02"} {
		if !slices.Contains(arguments, want) {
			t.Fatalf("arguments after re-enrollment = %v, missing %s", arguments, want)
		}
	}
	commands := slices.DeleteFunc(slices.Clone(arguments), func(argument string) bool { return argument != bridgeCommand })
	if slices.Contains(arguments, "https://old.example") || len(commands) != 1 {
		t.Fatalf("old enrollment options kept: %v", arguments)
	}
}
