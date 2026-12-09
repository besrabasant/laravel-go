// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"strings"
	"testing"
)

// TestClaudeSessionStartAsksForTheWatcher answers in Claude Code's format,
// and with nothing inside a relay background run.
func TestClaudeSessionStartAsksForTheWatcher(t *testing.T) {
	answer, err := claudeHookAnswer("SessionStart")
	output, _ := answer["hookSpecificOutput"].(map[string]any)
	context, _ := output["additionalContext"].(string)
	if err != nil || !strings.Contains(context, "relay:agent:live-session:watch --client=claude") {
		t.Fatalf("answer %v, err %v", answer, err)
	}
	t.Setenv("AGENT_RELAY_AUTONOMOUS_CHILD", "1")
	if answer, _ := claudeHookAnswer("SessionStart"); len(answer) != 0 {
		t.Fatalf("background run got %v", answer)
	}
}
