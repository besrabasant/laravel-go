// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// loadAutonomousState restores retry deadlines for messages left in the inbox.
func loadAutonomousState(path string) (map[int64]time.Time, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return map[int64]time.Time{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read autonomous relay state: %w", err)
	}
	return decodeAutonomousState(data)
}

// decodeAutonomousState validates the local JSON retry map before use.
func decodeAutonomousState(data []byte) (map[int64]time.Time, error) {
	var encoded map[string]time.Time
	if err := json.Unmarshal(data, &encoded); err != nil {
		return nil, fmt.Errorf("decode autonomous relay state: %w", err)
	}
	return parseAutonomousDeadlines(encoded)
}

// parseAutonomousDeadlines rejects invalid relay message IDs in persisted state.
func parseAutonomousDeadlines(encoded map[string]time.Time) (map[int64]time.Time, error) {
	deadlines := make(map[int64]time.Time, len(encoded))
	for rawID, deadline := range encoded {
		messageID, err := strconv.ParseInt(rawID, 10, 64)
		if err != nil || messageID <= 0 || deadline.IsZero() {
			return nil, fmt.Errorf("autonomous relay state contains an invalid deadline")
		}
		deadlines[messageID] = deadline
	}
	return deadlines, nil
}

// saveAutonomousState atomically persists retry deadlines with owner-only access.
func saveAutonomousState(path string, deadlines map[int64]time.Time) error {
	encoded, err := encodeAutonomousDeadlines(deadlines)
	if err != nil {
		return err
	}
	return writeAutonomousState(path, encoded)
}

// encodeAutonomousDeadlines serializes local message retry metadata.
func encodeAutonomousDeadlines(deadlines map[int64]time.Time) ([]byte, error) {
	encoded := make(map[string]time.Time, len(deadlines))
	for messageID, deadline := range deadlines {
		encoded[strconv.FormatInt(messageID, 10)] = deadline
	}
	return json.Marshal(encoded)
}

// writeAutonomousState replaces the state file only after its contents are synced.
func writeAutonomousState(path string, data []byte) error {
	temporary, err := os.CreateTemp(filepath.Dir(path), ".relay-state-*")
	if err != nil {
		return fmt.Errorf("create autonomous relay state: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	return writeAutonomousTemporary(temporary, temporaryPath, path, data)
}

// writeAutonomousTemporary protects, syncs, and installs one state snapshot.
func writeAutonomousTemporary(temporary *os.File, temporaryPath, path string, data []byte) error {
	if err := temporary.Chmod(0600); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("protect autonomous relay state: %w", err)
	}
	if _, err := temporary.Write(data); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("write autonomous relay state: %w", err)
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("sync autonomous relay state: %w", err)
	}
	return installAutonomousTemporary(temporary, temporaryPath, path)
}

// installAutonomousTemporary closes a synced snapshot before atomically renaming it.
func installAutonomousTemporary(temporary *os.File, temporaryPath, path string) error {
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close autonomous relay state: %w", err)
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return fmt.Errorf("install autonomous relay state: %w", err)
	}
	return nil
}
