// SPDX-License-Identifier: MIT
// Version: 1.0.0

package enrollclient

import (
	"fmt"
	"os"
	"path/filepath"
)

// antigravityHookEvents are the Antigravity CLI hook events Agent Relay
// answers, in the order hooks.json lists them.
var antigravityHookEvents = []string{"SessionStart", "PreInvocation", "Stop"}

// InstallAntigravityHooks adds the Agent Relay SessionStart, PreInvocation
// and Stop hooks to Antigravity's hooks.json, unless an agent-relay entry
// is already there. Other hooks are kept.
func InstallAntigravityHooks(executable string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("find user home: %w", err)
	}
	return installAntigravityHooksAt(antigravityHooksPath(home), executable)
}

// installAntigravityHooksAt edits the hooks file at path.
func installAntigravityHooksAt(path, executable string) error {
	hooks, err := readJSONObject(path)
	if err != nil {
		return err
	}
	if _, present := hooks[serverName]; present {
		return nil
	}
	hooks[serverName] = antigravityRelayHooks(executable)
	return writeAntigravityConfiguration(path, hooks)
}

// antigravityRelayHooks is the agent-relay entry: one command per event.
func antigravityRelayHooks(executable string) map[string]any {
	entry := map[string]any{"enabled": true}
	for _, event := range antigravityHookEvents {
		command := executable + " relay:agent:hook --client=antigravity --event=" + event
		entry[event] = []any{map[string]any{"type": "command", "command": command, "timeout": 10}}
	}
	return entry
}

// antigravityHooksPath is Antigravity's user hooks file.
func antigravityHooksPath(home string) string {
	return filepath.Join(home, ".gemini", "config", "hooks.json")
}
