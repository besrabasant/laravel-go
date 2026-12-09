// SPDX-License-Identifier: MIT
// Version: 1.0.0

package enrollclient

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// InstallClaudeSessionHook adds Claude Code's SessionStart hook that asks
// each interactive session to watch for relay messages, unless an Agent
// Relay SessionStart hook is already there. Other settings are kept.
func InstallClaudeSessionHook(executable string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("find user home: %w", err)
	}
	return installClaudeSessionHookAt(filepath.Join(home, ".claude", "settings.json"), executable)
}

// installClaudeSessionHookAt edits the settings file at path.
func installClaudeSessionHookAt(path, executable string) error {
	settings, err := readJSONObject(path)
	if err != nil {
		return err
	}
	hooks := objectAt(settings, "hooks")
	starts, _ := hooks["SessionStart"].([]any)
	if hasRelayHook(starts) {
		return nil
	}
	command := executable + " relay:agent:hook --client=claude --event=SessionStart"
	hooks["SessionStart"] = append(starts, map[string]any{"hooks": []any{map[string]any{"type": "command", "command": command, "timeout": 10}}})
	settings["hooks"] = hooks
	return writeJSONPrivate(path, settings)
}

// objectAt is the object under key, created when missing.
func objectAt(parent map[string]any, key string) map[string]any {
	object, _ := parent[key].(map[string]any)
	if object == nil {
		object = map[string]any{}
	}
	return object
}

// hasRelayHook reports whether a SessionStart entry already runs Agent Relay.
func hasRelayHook(entries []any) bool {
	encoded, _ := json.Marshal(entries)
	return strings.Contains(string(encoded), "agent-relay")
}

// readJSONObject reads a JSON object file; a missing file is empty.
func readJSONObject(path string) (map[string]any, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]any{}, nil
	}
	if err != nil {
		return nil, err
	}
	var object map[string]any
	if err := json.Unmarshal(data, &object); err != nil {
		return nil, fmt.Errorf("%s is not valid JSON; fix it and run setup again: %w", path, err)
	}
	return object, nil
}

// HasClaudeSessionHook reports whether Claude Code's user settings run an
// Agent Relay SessionStart hook.
func HasClaudeSessionHook() (bool, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return false, fmt.Errorf("find user home: %w", err)
	}
	settings, err := readJSONObject(filepath.Join(home, ".claude", "settings.json"))
	if err != nil {
		return false, err
	}
	starts, _ := objectAt(settings, "hooks")["SessionStart"].([]any)
	return hasRelayHook(starts), nil
}
