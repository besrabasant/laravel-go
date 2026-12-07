// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import "testing"

// TestForegroundNeedsARunningForegroundGroup reads state and groups after
// the command name, even when the name holds ") ".
func TestForegroundNeedsARunningForegroundGroup(t *testing.T) {
	cases := map[string]bool{
		"40 (codex) S 1 40 40 34816 40 0":   true,
		"40 (co) dex) R 1 40 40 34816 40 0": true,
		"40 (codex) T 1 40 40 34816 40 0":   false,
		"40 (codex) t 1 40 40 34816 40 0":   false,
		"40 (codex) S 1 40 40 34816 52 0":   false,
		"40 (codex) S 1 40 40 0 -1 0":       false,
		"40 (codex) S 1 40":                 false,
	}
	for stat, want := range cases {
		if foregroundOnTerminal(stat) != want {
			t.Errorf("%q: want %v", stat, want)
		}
	}
}
