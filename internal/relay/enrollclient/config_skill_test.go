// SPDX-License-Identifier: MIT
// Version: 1.0.0

package enrollclient

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"app/internal/relay"
)

// TestInstallSkillUsesEachClientsGlobalSkillDirectory installs watcher guidance in each agent's user scope.
func TestInstallSkillUsesEachClientsGlobalSkillDirectory(t *testing.T) {
	for client, directory := range skillDirectories() {
		t.Run(string(client), func(t *testing.T) { assertInstalledSkill(t, client, directory) })
	}
}

// skillDirectories maps supported agent clients to their expected user-level skill folders.
func skillDirectories() map[relay.AgentClient]string {
	return map[relay.AgentClient]string{
		relay.ClientCodex:       ".codex/skills/agent-relay",
		relay.ClientClaude:      ".claude/skills/agent-relay",
		relay.ClientAntigravity: ".gemini/config/skills/agent-relay",
	}
}

// assertInstalledSkill verifies the generated watcher instructions and their private file mode.
func assertInstalledSkill(t *testing.T, client relay.AgentClient, directory string) {
	t.Helper()
	if err := InstallSkill(client); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(os.Getenv("HOME"), filepath.FromSlash(directory), "SKILL.md")
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "check `read_inbox` at the beginning of each work turn") {
		t.Fatalf("installed skill contents = (%q, %v)", data, err)
	}
	assertPrivateSkill(t, path)
}

// assertPrivateSkill checks generated agent instructions are not readable by other users.
func assertPrivateSkill(t *testing.T, path string) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("skill file = (%v, %v), want permissions 0600", info, err)
	}
}
