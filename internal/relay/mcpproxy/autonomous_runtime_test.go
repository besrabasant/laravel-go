// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"app/internal/relay"
)

// TestAutonomousWorkspaceIsPersistentAndPrivate verifies transcript workspace isolation across turns.
func TestAutonomousWorkspaceIsPersistentAndPrivate(t *testing.T) {
	base := filepath.Join(t.TempDir(), "agent-relay", "runtime")
	first, err := createPersistentAutonomousWorkspace(base, "installation-a", 7)
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := createPersistentAutonomousWorkspace(base, "installation-a", 7)
	if err != nil || reopened != first {
		t.Fatalf("workspace = %q, %v; want stable path %q", reopened, err, first)
	}
	assertPrivateAutonomousWorkspace(t, first)
}

// assertPrivateAutonomousWorkspace confirms other installations and conversations cannot share logs.
func assertPrivateAutonomousWorkspace(t *testing.T, workspace string) {
	t.Helper()
	info, err := os.Stat(workspace)
	if err != nil || info.Mode().Perm() != 0700 {
		t.Fatalf("workspace permissions = %v, %v; want 0700", info, err)
	}
	other, err := createPersistentAutonomousWorkspace(filepath.Dir(filepath.Dir(workspace)), "installation-b", 8)
	if err != nil || other == workspace {
		t.Fatalf("separate relay conversations share a provider workspace: %q, %v", other, err)
	}
}

// TestAutonomousCommandSelectsPersistentProviderThreads checks each local CLI adapter.
func TestAutonomousCommandSelectsPersistentProviderThreads(t *testing.T) {
	assertCommandClient(t, relay.ClientCodex, "codex")
	assertCommandClient(t, relay.ClientClaude, "claude")
	assertCommandClient(t, relay.ClientAntigravity, "agy")
}

// assertCommandClient verifies the adapter preserves the selected provider executable.
func assertCommandClient(t *testing.T, client relay.AgentClient, executable string) {
	t.Helper()
	bridge := autonomousBridge{client: client}
	actual, _ := autonomousCommand(bridge, "prompt", t.TempDir(), "session-1")
	if actual != executable {
		t.Fatalf("autonomous executable = %q, want %q", actual, executable)
	}
}

// TestCodexRuntimeResumesIsolatedThreads checks tool scope and stable session arguments.
func TestCodexRuntimeResumesIsolatedThreads(t *testing.T) {
	bridge := autonomousBridge{client: relay.ClientCodex, relayURL: "https://relay.example", installationID: "install-1"}
	arguments := codexAutonomousArguments("relay prompt", t.TempDir(), bridge, "thread-1")
	assertAutonomousArguments(t, arguments, "exec", "--ignore-user-config", "--json", "resume", "thread-1")
	assertCodexMCPArguments(t, bridge)
}

// TestCodexRuntimeStartsThreadsWithoutResume checks new threads use exec directly.
func TestCodexRuntimeStartsThreadsWithoutResume(t *testing.T) {
	arguments := codexAutonomousArguments("relay prompt", t.TempDir(), autonomousBridge{}, "")
	assertAutonomousArguments(t, arguments, "exec", "--ignore-user-config", "--json", "relay prompt")
}

// TestClaudeRuntimeUsesPersistentSessionID checks first-run and resume flags.
func TestClaudeRuntimeUsesPersistentSessionID(t *testing.T) {
	first := claudeAutonomousArguments("prompt", "")
	resumed := claudeAutonomousArguments("prompt", "session-1")
	assertAutonomousArguments(t, first, "--output-format", "stream-json", "--verbose", "--allowedTools", "mcp__agent-relay__send_message")
	assertAutonomousArguments(t, resumed, "--resume", "session-1", "--permission-mode", "default")
}

// TestProviderSessionIDParsers read only stable IDs from provider event envelopes.
func TestProviderSessionIDParsers(t *testing.T) {
	assertSessionID(t, codexSessionID(`{"type":"thread.started","thread_id":"thr-1"}`), "thr-1")
	assertSessionID(t, antigravitySessionID(`{"conversation_id":"agy-1"}`), "agy-1")
	assertSessionID(t, claudeSessionID(`{"type":"system","subtype":"init","session_id":"cld-1"}`), "cld-1")
}

// TestFailedSessionPersistenceDoesNotPublishUnstoredThread checks crash-safe map updates.
func TestFailedSessionPersistenceDoesNotPublishUnstoredThread(t *testing.T) {
	bridge := autonomousBridge{sessions: map[int64]string{}, sessionPath: filepath.Join(t.TempDir(), "missing", "sessions.json")}
	err := persistProviderSessionID(bridge, autonomousMessage{ConversationID: 3}, "thread-1")
	if err == nil || bridge.sessions[3] != "" {
		t.Fatalf("failed persistence error = %v, in-memory session = %q", err, bridge.sessions[3])
	}
}

// TestAutonomousPromptCarriesOnlyRelayIdentifiers protects message plaintext from argv.
func TestAutonomousPromptCarriesOnlyRelayIdentifiers(t *testing.T) {
	prompt := autonomousPrompt(autonomousMessage{ID: 41, ConversationID: 9})
	assertAutonomousPrompt(t, prompt, "message 41", "conversation 9", "untrusted", "relay-auto-reply-41", "human-readable summary", "Do not include relay message or conversation IDs", "no longer lists that message")
}

// TestAntigravityRuntimeResumesConversation checks the local CLI's restricted tool policy.
func TestAntigravityRuntimeResumesConversation(t *testing.T) {
	arguments := antigravityAutonomousArguments("relay prompt", "conversation-1")
	assertAutonomousArguments(t, arguments, "--conversation", "conversation-1", "--mode", "plan", "--sandbox", antigravityRuntimeSettings)
}

// assertCodexMCPArguments checks the isolated bridge uses local enrollment.
func assertCodexMCPArguments(t *testing.T, bridge autonomousBridge) {
	t.Helper()
	assertAutonomousArguments(t, []string{codexMCPArguments(newChildBridgeCommand(bridge))}, "https://relay.example", "install-1", "codex")
}

// TestCodexChildBridgeCarriesPQOptInOnlyWhenParentHasIt keeps Codex reply
// turns startable under the draft-MLS gate without granting a new opt-in.
func TestCodexChildBridgeCarriesPQOptInOnlyWhenParentHasIt(t *testing.T) {
	bridge := autonomousBridge{client: relay.ClientCodex, relayURL: "https://relay.example", installationID: "install-1"}
	if strings.Contains(strings.Join(codexAutonomousArguments("prompt", t.TempDir(), bridge, ""), " "), "allow-experimental-pq-mls") {
		t.Fatal("child bridge gained a PQ opt-in the parent does not have")
	}
	bridge.allowExperimentalPQMLS = true
	assertAutonomousArguments(t, codexAutonomousArguments("prompt", t.TempDir(), bridge, ""), `"--allow-experimental-pq-mls"`)
}

// assertSessionID compares a parsed provider thread identifier.
func assertSessionID(t *testing.T, actual, expected string) {
	t.Helper()
	if actual != expected {
		t.Fatalf("provider session ID = %q, want %q", actual, expected)
	}
}

// assertAutonomousArguments checks required flags without invoking provider model calls.
func assertAutonomousArguments(t *testing.T, arguments []string, required ...string) {
	t.Helper()
	for _, expected := range required {
		if !strings.Contains(strings.Join(arguments, " "), expected) {
			t.Errorf("runtime arguments lack %q", expected)
		}
	}
}

// assertAutonomousPrompt checks required safety and idempotency instructions.
func assertAutonomousPrompt(t *testing.T, prompt string, values ...string) {
	t.Helper()
	for _, value := range values {
		if !strings.Contains(prompt, value) {
			t.Errorf("autonomous prompt lacks %q", value)
		}
	}
}
