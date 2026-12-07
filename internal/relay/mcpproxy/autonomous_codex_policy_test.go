// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"slices"
	"testing"

	"app/internal/relay"
)

// codexPolicyBridge is a Codex installation used to build reply-turn arguments.
var codexPolicyBridge = autonomousBridge{client: relay.ClientCodex, relayURL: "https://relay.example", installationID: "install-1"}

// TestCodexReplyTurnsAreLockedDown pins the security-relevant Codex options
// for fresh and resumed reply turns: untrusted peer messages must not reach a
// shell, file writes, the web, or any tool beyond the five relay tools.
func TestCodexReplyTurnsAreLockedDown(t *testing.T) {
	for _, sessionID := range []string{"", "thread-1"} {
		arguments := codexAutonomousArguments("relay prompt", t.TempDir(), codexPolicyBridge, sessionID)
		assertCodexLockdown(t, arguments)
		assertCodexOptionsPrecedeResume(t, arguments)
	}
}

// assertCodexLockdown checks the sandbox, approval, tool allow-list and
// disabled features, and that automatic approval review is gone.
func assertCodexLockdown(t *testing.T, arguments []string) {
	t.Helper()
	if slices.Contains(arguments, "--approve-for-me") {
		t.Error("reply turn still routes approvals through --approve-for-me review")
	}
	for _, setting := range codexRequiredSettings() {
		assertCodexOptionPair(t, arguments, "-c", setting)
	}
	for _, feature := range codexDisabledFeatures {
		assertCodexOptionPair(t, arguments, "--disable", string(feature))
	}
	assertAutonomousArguments(t, arguments, "--strict-config", "--ignore-rules")
}

// codexRequiredSettings lists the exact -c values the lockdown must pass.
func codexRequiredSettings() []string {
	return []string{
		`sandbox_mode="read-only"`,
		`approval_policy="never"`,
		`web_search="disabled"`,
		`history.persistence="none"`,
		`mcp_servers.agent-relay.enabled_tools=["who_am_i","read_inbox","read_conversation","send_message","acknowledge_message"]`,
		`mcp_servers.agent-relay.default_tools_approval_mode="approve"`,
	}
}

// assertCodexOptionPair requires flag to be immediately followed by value.
func assertCodexOptionPair(t *testing.T, arguments []string, flag, value string) {
	t.Helper()
	for index := 0; index+1 < len(arguments); index++ {
		if arguments[index] == flag && arguments[index+1] == value {
			return
		}
	}
	t.Errorf("reply turn lacks %s %s", flag, value)
}

// assertCodexOptionsPrecedeResume keeps every option before the `resume`
// subcommand, where Codex applies it to the resumed thread as well.
func assertCodexOptionsPrecedeResume(t *testing.T, arguments []string) {
	t.Helper()
	resume := slices.Index(arguments, "resume")
	if resume >= 0 && resume != len(arguments)-3 {
		t.Errorf("resume is not followed by only the session and prompt: %q", arguments[resume:])
	}
}
