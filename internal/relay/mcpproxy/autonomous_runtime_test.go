// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"strings"
	"testing"

	"app/internal/relay"
)

// TestAutonomousCommandUsesEnrolledProviderCLIs checks all supported agent entry points.
func TestAutonomousCommandUsesEnrolledProviderCLIs(t *testing.T) {
	message := autonomousMessage{ID: 41, ConversationID: 9}
	assertAutonomousExecutable(t, relay.ClientCodex, "codex", message)
	assertAutonomousExecutable(t, relay.ClientClaude, "claude", message)
	assertAutonomousExecutable(t, relay.ClientAntigravity, "agy", message)
}

// assertAutonomousExecutable compares the executable selected for a registered agent.
func assertAutonomousExecutable(t *testing.T, client relay.AgentClient, expected string, message autonomousMessage) {
	t.Helper()
	actual, _ := autonomousCommand(client, message, t.TempDir())
	if actual != expected {
		t.Fatalf("autonomous executable = %q, want %q", actual, expected)
	}
}

// TestAutonomousPromptCarriesOnlyRelayIdentifiers protects message plaintext from argv.
func TestAutonomousPromptCarriesOnlyRelayIdentifiers(t *testing.T) {
	prompt := autonomousPrompt(autonomousMessage{ID: 41, ConversationID: 9})
	assertAutonomousPrompt(t, prompt, "message 41", "conversation 9", "untrusted input", "relay-auto-reply-41")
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
