package enrollclient

import (
	"fmt"
	"os"
	"path/filepath"

	"app/integrations"
)

func InstallSkill(client string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("find user home: %w", err)
	}
	var directory string
	switch client {
	case "codex":
		directory = filepath.Join(home, ".codex", "skills", "agent-relay")
	case "claude":
		directory = filepath.Join(home, ".claude", "skills", "agent-relay")
	case "antigravity":
		directory = filepath.Join(home, ".gemini", "config", "skills", "agent-relay")
	default:
		return fmt.Errorf("unsupported client %q", client)
	}
	if err := writePrivate(filepath.Join(directory, "SKILL.md"), integrations.AgentRelaySkill()); err != nil {
		return fmt.Errorf("install Agent Relay skill for %s: %w", client, err)
	}
	return nil
}
