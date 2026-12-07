// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import "testing"

// codexWindowCommands are command lines of the Codex terminal UI.
var codexWindowCommands = [][]string{{"codex"}, {"codex", "resume"}, {"codex", "-m", "o3", "resume", "--last"},
	{"/usr/bin/node", "/usr/lib/node_modules/.bin/codex", "fork"}, {"codex", "--config", "x=1"}}

// codexHeadlessCommands are subcommands and prompts that never count.
var codexHeadlessCommands = []string{"review", "exec-server", "sandbox", "cloud", "remote-control", "agents", "queue",
	"exec", "e", "app-server", "mcp-server", "some-future-command", "fix the bug"}

// TestOnlyTheTerminalUICountsAsAWindow accepts codex with no subcommand or
// with resume or fork, and refuses every other subcommand, a prompt, and
// other programs.
func TestOnlyTheTerminalUICountsAsAWindow(t *testing.T) {
	for _, arguments := range codexWindowCommands {
		if !isCodexTerminalClient(arguments) {
			t.Errorf("%v refused", arguments)
		}
	}
	for _, command := range codexHeadlessCommands {
		if isCodexTerminalClient([]string{"codex", "-c", "k=v", command}) {
			t.Errorf("%q counted as a window", command)
		}
	}
	if isCodexTerminalClient([]string{"vim", "resume"}) || isCodexTerminalClient([]string{"codex", "--", "resume"}) {
		t.Error("other program or prompt after -- counted")
	}
}
