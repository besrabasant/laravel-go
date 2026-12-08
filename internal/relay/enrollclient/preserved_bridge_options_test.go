// SPDX-License-Identifier: MIT
// Version: 1.0.0

package enrollclient

import (
	"path/filepath"
	"slices"
	"testing"
)

// TestLiveSessionOptionsKeepsOnlyLiveFlagsWithValues checks both value
// forms are kept and other options dropped.
func TestLiveSessionOptionsKeepsOnlyLiveFlagsWithValues(t *testing.T) {
	arguments := []string{"relay:agent:proxy", "--url", "https://relay.example", "--live-session-delivery",
		"--live-session-peer", "12", "--live-session-peer=15", "--live-session-claim-timeout=2m", "--allow-experimental-pq-mls"}
	want := []string{"--live-session-delivery", "--live-session-peer", "12", "--live-session-peer=15", "--live-session-claim-timeout=2m"}
	if got := liveSessionOptions(arguments); !slices.Equal(got, want) {
		t.Fatalf("kept %v, want %v", got, want)
	}
}

// TestReenrollingCodexKeepsLiveSessionFlags rewrites an entry that carried
// live-session options and checks they survive.
func TestReenrollingCodexKeepsLiveSessionFlags(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".codex", "config.toml")
	writeTestFile(t, path, "[mcp_servers.agent-relay]\ncommand = \"/opt/agent-relay\"\nargs = [\"relay:agent:proxy\", \"--live-session-delivery\", \"--live-session-peer=12\"]\n")
	installCodexTestClient(t)
	arguments := codexEntryArguments(path)
	if !slices.Contains(arguments, "--live-session-delivery") || !slices.Contains(arguments, "--live-session-peer=12") || !slices.Contains(arguments, "--installation-id=install-02") {
		t.Fatalf("arguments after re-enrollment = %v", arguments)
	}
}
