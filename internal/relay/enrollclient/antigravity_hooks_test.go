// SPDX-License-Identifier: MIT
// Version: 1.0.0

package enrollclient

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAntigravityHooksAreAddedOnceAndKeepOtherHooks adds the three hooks
// beside the person's own, and a second run changes nothing.
func TestAntigravityHooksAreAddedOnceAndKeepOtherHooks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hooks.json")
	writeTestFile(t, path, `{"my-linter":{"enabled":true,"Stop":[{"type":"command","command":"lint"}]}}`)
	for range 2 {
		if err := installAntigravityHooksAt(path, "/bin/agent-relay"); err != nil {
			t.Fatal(err)
		}
	}
	data, _ := os.ReadFile(path)
	text := string(data)
	if strings.Count(text, "--client=antigravity --event=PreInvocation") != 1 || !strings.Contains(text, `"command": "lint"`) {
		t.Fatalf("hooks = %s", text)
	}
}
