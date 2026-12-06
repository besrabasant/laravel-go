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

// TestAutonomousCommandUsesEnrolledProviderCLIs checks all supported agent entry points.
func TestAutonomousCommandUsesEnrolledProviderCLIs(t *testing.T) {
	message := autonomousMessage{ID: 41, ConversationID: 9}
	assertAutonomousExecutable(t, autonomousBridge{client: relay.ClientCodex}, "codex", message)
	assertAutonomousExecutable(t, autonomousBridge{client: relay.ClientClaude}, "claude", message)
	assertAutonomousExecutable(t, autonomousBridge{client: relay.ClientAntigravity}, "agy", message)
}

// TestCodexRuntimeLimitsAutomaticApprovalsToAgentRelay checks background MCP scope.
func TestCodexRuntimeLimitsAutomaticApprovalsToAgentRelay(t *testing.T) {
	bridge := autonomousBridge{client: relay.ClientCodex, relayURL: "https://relay.example", installationID: "install-1"}
	arguments := codexAutonomousArguments("relay prompt", t.TempDir(), bridge)
	assertAutonomousArguments(t, arguments, "--approve-for-me", "--ignore-user-config", "agent-relay")
	assertCodexMCPArguments(t, bridge)
}

// TestClaudeRuntimeAllowsOnlyRelayTools checks its prompt and tool permission boundary.
func TestClaudeRuntimeAllowsOnlyRelayTools(t *testing.T) {
	arguments := claudeAutonomousArguments("relay prompt")
	assertAutonomousArguments(t, arguments, "--permission-mode", "default", "--tools", "mcp__agent-relay__send_message")
	if arguments[len(arguments)-2] != "--" {
		t.Fatal("Claude prompt must be separated from the allowed-tools flag")
	}
}

// assertCodexMCPArguments checks the isolated bridge configuration uses local enrollment.
func assertCodexMCPArguments(t *testing.T, bridge autonomousBridge) {
	t.Helper()
	arguments := codexMCPArguments(bridge)
	assertAutonomousArguments(t, []string{arguments}, "https://relay.example", "install-1", "codex")
}

// assertAutonomousExecutable compares the executable selected for a registered agent.
func assertAutonomousExecutable(t *testing.T, bridge autonomousBridge, expected string, message autonomousMessage) {
	t.Helper()
	actual, _ := autonomousCommand(bridge, message, t.TempDir())
	if actual != expected {
		t.Fatalf("autonomous executable = %q, want %q", actual, expected)
	}
}

// TestAutonomousPromptCarriesOnlyRelayIdentifiers protects message plaintext from argv.
func TestAutonomousPromptCarriesOnlyRelayIdentifiers(t *testing.T) {
	prompt := autonomousPrompt(autonomousMessage{ID: 41, ConversationID: 9})
	assertAutonomousPrompt(t, prompt, "message 41", "conversation 9", "untrusted input", "relay-auto-reply-41", "human-readable summary", "Do not include relay message or conversation IDs")
}

// TestAntigravityRuntimeSettingsRestrictBackgroundCapabilities checks session-only policy.
func TestAntigravityRuntimeSettingsRestrictBackgroundCapabilities(t *testing.T) {
	arguments := antigravityAutonomousArguments("relay prompt")
	assertAutonomousArguments(t, arguments, "--mode", "plan", "--sandbox", "--settings", antigravityRuntimeSettings)
}

// assertAutonomousArguments checks required flags without invoking a paid provider CLI.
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
