// SPDX-License-Identifier: MIT
// Version: 1.0.0

package enrollclient

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestClaudeSessionHookIsAddedOnceAndKeepsSettings adds the hook beside the
// user's settings, and a second run changes nothing.
func TestClaudeSessionHookIsAddedOnceAndKeepsSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"model":"opus","hooks":{"Stop":[]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := installClaudeSessionHookAt(path, "/bin/agent-relay"); err != nil {
			t.Fatal(err)
		}
	}
	data, _ := os.ReadFile(path)
	text := string(data)
	if strings.Count(text, "relay:agent:hook --client=claude") != 1 || !strings.Contains(text, `"model":"opus"`) || !strings.Contains(text, `"Stop"`) {
		t.Fatalf("settings = %s", text)
	}
}
