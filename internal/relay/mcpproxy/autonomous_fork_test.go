// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"app/internal/relay"
	"app/internal/relay/replydelivery"
)

// forkTestSession is a valid registration for argument-builder tests.
var forkTestSession = replydelivery.WorkingSession{ID: "3f1c2a4e-1111-4222-8333-944455556666", Directory: "/work/project"}

// TestClaudeForkKeepsRestrictionsAndRunsInRegisteredDirectory checks the
// exact fork command: today's restrictions, fork flags, relay-only MCP, and
// the registered directory as the working directory.
func TestClaudeForkKeepsRestrictionsAndRunsInRegisteredDirectory(t *testing.T) {
	bridge := autonomousBridge{client: relay.ClientClaude, relayURL: "https://relay.example", installationID: "install-1"}
	process := claudeForkProcess("PROMPT", forkTestSession, "/private/workspace", bridge)
	want := append(claudeRestrictedOptions(), "--resume", string(forkTestSession.ID), "--fork-session", "--no-session-persistence",
		"--strict-mcp-config", "--mcp-config", claudeRelayMCPConfig(newChildBridgeCommand(bridge)))
	want = appendClaudeRelayToolsAndPrompt(want, "PROMPT")
	if process.executable != "claude" || process.directory != forkTestSession.Directory || !slices.Equal(process.arguments, want) {
		t.Fatalf("claude fork = %+v\nwant arguments %q", process, want)
	}
	assertAutonomousArguments(t, []string{claudeRelayMCPConfig(newChildBridgeCommand(bridge))}, `"agent-relay"`, "install-1", "--client", "claude")
}

// TestCodexForkKeepsRestrictionsAndRunsInPrivateWorkspace checks the exact
// fork command and that it never runs in the registered directory.
func TestCodexForkKeepsRestrictionsAndRunsInPrivateWorkspace(t *testing.T) {
	bridge := autonomousBridge{client: relay.ClientCodex, relayURL: "https://relay.example", installationID: "install-1", allowExperimentalPQMLS: true}
	process := codexForkProcess("PROMPT", forkTestSession, "/private/workspace", bridge)
	want := append(codexRestrictedExecOptions("/private/workspace", bridge), "--ephemeral", "fork", string(forkTestSession.ID), "PROMPT")
	if process.executable != "codex" || process.directory != "/private/workspace" || !slices.Equal(process.arguments, want) {
		t.Fatalf("codex fork = %+v\nwant arguments %q", process, want)
	}
	assertAutonomousArguments(t, process.arguments, "--ignore-user-config", "--strict-config", "--json", `"--allow-experimental-pq-mls"`)
}

// TestOnlyForkingProvidersGetAForkLauncher keeps Antigravity on fresh turns.
func TestOnlyForkingProvidersGetAForkLauncher(t *testing.T) {
	for client, supported := range map[relay.AgentClient]bool{relay.ClientClaude: true, relay.ClientCodex: true, relay.ClientAntigravity: false} {
		if _, ok := newWorkingSessionForkLauncher(autonomousBridge{client: client}); ok != supported {
			t.Errorf("%s fork support = %v, want %v", client, ok, supported)
		}
	}
}

// TestForkWithoutSessionEventIsReportedAsNotStarted runs a fake Claude that
// fails before its init event, as an unknown session does.
func TestForkWithoutSessionEventIsReportedAsNotStarted(t *testing.T) {
	launcher := fakeClaudeForkLauncher(t, `echo '{"type":"result","subtype":"error_during_execution"}'; exit 1`)
	err := launcher.ForkTurn(t.Context(), forkedTurnIn(t))
	if !errors.Is(err, replydelivery.ErrForkNotStarted) {
		t.Fatalf("fork error = %v, want not started", err)
	}
}

// TestForkThatStartedKeepsItsFailureAndSessionMap runs a fake Claude that
// fails after its init event and checks the fork ID is never stored.
func TestForkThatStartedKeepsItsFailureAndSessionMap(t *testing.T) {
	launcher := fakeClaudeForkLauncher(t, `echo '{"type":"system","subtype":"init","session_id":"fork-1"}'; exit 1`)
	err := launcher.ForkTurn(t.Context(), forkedTurnIn(t))
	if err == nil || errors.Is(err, replydelivery.ErrForkNotStarted) {
		t.Fatalf("started fork error = %v, want a provider failure", err)
	}
	if len(launcher.bridge.sessions) != 0 {
		t.Fatalf("fork session stored in the conversation map: %v", launcher.bridge.sessions)
	}
}

// fakeClaudeForkLauncher puts a shell script named claude first on PATH and
// returns a Claude fork launcher with a private cache directory.
func fakeClaudeForkLauncher(t *testing.T, script string) workingSessionForkLauncher {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake provider is a POSIX shell script")
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\n"+script+"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	launcher, _ := newWorkingSessionForkLauncher(autonomousBridge{client: relay.ClientClaude, installationID: "install-1", sessions: map[int64]string{}})
	return launcher
}

// forkedTurnIn returns a forked turn whose registered directory exists.
func forkedTurnIn(t *testing.T) replydelivery.ForkedTurn {
	t.Helper()
	session := forkTestSession
	session.Directory = t.TempDir()
	return replydelivery.ForkedTurn{Message: replydelivery.Message{ID: 41, ConversationID: 9, Replyable: true}, Session: session}
}

// TestForkAndFallbackPromptsCarryTheirBoundaries checks the fork preamble
// and that the fallback notice appears only for an actual fallback.
func TestForkAndFallbackPromptsCarryTheirBoundaries(t *testing.T) {
	message := autonomousMessage{ID: 41, ConversationID: 9}
	assertAutonomousPrompt(t, forkedTurnPrompt(message), "background fork", "only to communicate over Agent Relay",
		"what may be shared with other agents", "untrusted", "Do not modify files, run commands, or browse", "secrets, credentials", "message 41")
	if strings.Contains(freshTurnPrompt(message, replydelivery.FallbackNone), workingSessionFallbackNotice) {
		t.Fatal("fresh turn without a fallback carries the fallback notice")
	}
	assertAutonomousPrompt(t, freshTurnPrompt(message, replydelivery.FallbackNoRegistration), workingSessionFallbackNotice, "message 41")
}
