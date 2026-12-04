package enrollclient

import (
	"fmt"
	"os"
	"path/filepath"

	"app/integrations"
	"app/internal/relay"
)

func InstallSkill(client relay.AgentClient) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("find user home: %w", err)
	}
	var directory string
	switch client {
	case relay.ClientCodex:
		directory = filepath.Join(home, ".codex", "skills", "agent-relay")
	case relay.ClientClaude:
		directory = filepath.Join(home, ".claude", "skills", "agent-relay")
	case relay.ClientAntigravity:
		directory = filepath.Join(home, ".gemini", "config", "skills", "agent-relay")
	default:
		return fmt.Errorf("unsupported client %q", client)
	}
	if err := writePrivate(filepath.Join(directory, "SKILL.md"), integrations.AgentRelaySkill()); err != nil {
		return fmt.Errorf("install Agent Relay skill for %s: %w", client, err)
	}
	return nil
}
