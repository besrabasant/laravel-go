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
var forkTestSession = replydelivery.WorkingSession{
	ID: "3f1c2a4e-1111-4222-8333-944455556666", Directory: "/work/project", AllowedPeers: replydelivery.PeerAllowlist{12},
}

// wantClaudeForkArguments is the complete pinned Claude fork command line
// for conversation 9 and sender 12 of install-1, with HOME set to /home/test.
var wantClaudeForkArguments = []string{
	"-p", "--permission-mode", "default", "--tools", "", "--permission-prompts", "none", "--output-format", "stream-json", "--verbose",
	"--resume", "3f1c2a4e-1111-4222-8333-944455556666", "--fork-session", "--no-session-persistence",
	"--settings", `{"disableAllHooks":true}`, "--strict-mcp-config", "--mcp-config",
	`{"mcpServers":{"agent-relay":{"args":["relay:agent:proxy","--url","https://relay.example","--installation-id=install-1","--client","claude","--allow-experimental-pq-mls","--only-conversation=9","--only-peer=12"],"command":"/home/test/.local/bin/agent-relay"}}}`,
	"--allowedTools", "mcp__agent-relay__who_am_i", "--allowedTools", "mcp__agent-relay__read_inbox",
	"--allowedTools", "mcp__agent-relay__read_conversation", "--allowedTools", "mcp__agent-relay__send_message",
	"--allowedTools", "mcp__agent-relay__acknowledge_message",
	"--disallowedTools", "mcp__agent-relay__list_agents", "--disallowedTools", "mcp__agent-relay__list_conversations",
	"--disallowedTools", "mcp__agent-relay__create_conversation", "--disallowedTools", "mcp__agent-relay__remove_member",
	"--disallowedTools", "mcp__agent-relay__send_encrypted_message", "--disallowedTools", "mcp__agent-relay__publish_key_package",
	"--disallowedTools", "mcp__agent-relay__replace_key_package", "--disallowedTools", "mcp__agent-relay__consume_key_package",
	"--disallowedTools", "mcp__agent-relay__get_peer_fingerprint", "--disallowedTools", "mcp__agent-relay__pin_peer_identity",
	"--disallowedTools", "mcp__agent-relay__get_pinned_peer_identity", "--disallowedTools", "mcp__agent-relay__rotate_peer_identity_pin",
	"--disallowedTools", "mcp__agent-relay__rotate_my_identity", "--disallowedTools", "mcp__agent-relay__recover_missed_commit",
	"--disallowedTools", "mcp__agent-relay__my_identity_fingerprint",
	"--disallowedTools", "mcp__agent-relay__register_session", "--disallowedTools", "mcp__agent-relay__retire_session", "--disallowedTools", "mcp__agent-relay__list_sessions",
	"--disallowedTools", "mcp__agent-relay__open_session_request", "--disallowedTools", "mcp__agent-relay__answer_session_request",
	"--disallowedTools", "mcp__agent-relay__get_session_request", "--disallowedTools", "mcp__agent-relay__list_session_requests",
	"--disallowedTools", "mcp__agent-relay__ask_session_user", "--disallowedTools", "mcp__agent-relay__answer_session_question",
	"--disallowedTools", "mcp__agent-relay__cancel_session_request",
	"--", "PROMPT",
}

// TestClaudeForkArgumentsArePinned checks the exact fork command: today's
// restrictions, fork flags, hooks off, a conversation-scoped relay bridge,
// the allow and deny lists, and the registered directory.
func TestClaudeForkArgumentsArePinned(t *testing.T) {
	t.Setenv("HOME", "/home/test")
	bridge := autonomousBridge{client: relay.ClientClaude, relayURL: "https://relay.example", installationID: "install-1", allowExperimentalPQMLS: true}
	turn := replydelivery.ForkedTurn{Message: replydelivery.Message{ID: 41, ConversationID: 9, Sender: 12}, Session: forkTestSession}
	process := claudeForkProcess("PROMPT", turn, bridge)
	if process.executable != "claude" || process.directory != forkTestSession.Directory || !slices.Equal(process.arguments, wantClaudeForkArguments) {
		t.Fatalf("claude fork = %q in %q\nwant %q", process.arguments, process.directory, wantClaudeForkArguments)
	}
}

// TestOnlyClaudeGetsAForkLauncher keeps Codex and Antigravity on fresh turns.
func TestOnlyClaudeGetsAForkLauncher(t *testing.T) {
	for client, supported := range map[relay.AgentClient]bool{relay.ClientClaude: true, relay.ClientCodex: false, relay.ClientAntigravity: false} {
		if _, ok := newWorkingSessionForkLauncher(autonomousBridge{client: client}); ok != supported || CanForkWorkingSession(client) != supported {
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
// returns a Claude fork launcher.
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
	launcher, _ := newWorkingSessionForkLauncher(autonomousBridge{client: relay.ClientClaude, installationID: "install-1", sessions: map[int64]string{}})
	return launcher
}

// forkedTurnIn returns a forked turn whose registered directory exists.
func forkedTurnIn(t *testing.T) replydelivery.ForkedTurn {
	t.Helper()
	session := forkTestSession
	session.Directory = t.TempDir()
	return replydelivery.ForkedTurn{Message: replydelivery.Message{ID: 41, ConversationID: 9, Sender: 12, Replyable: true}, Session: session}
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
