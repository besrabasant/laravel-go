// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
)

// loadAutonomousSessions restores provider session IDs keyed by relay conversation.
func loadAutonomousSessions(path string) (map[int64]string, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return map[int64]string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read autonomous session map: %w", err)
	}
	return decodeAutonomousSessions(data)
}

// decodeAutonomousSessions validates a local provider-session map before use.
func decodeAutonomousSessions(data []byte) (map[int64]string, error) {
	var encoded map[string]string
	if err := json.Unmarshal(data, &encoded); err != nil {
		return nil, fmt.Errorf("decode autonomous session map: %w", err)
	}
	return parseAutonomousSessions(encoded)
}

// parseAutonomousSessions rejects malformed conversation keys and empty session IDs.
func parseAutonomousSessions(encoded map[string]string) (map[int64]string, error) {
	sessions := make(map[int64]string, len(encoded))
	for rawID, sessionID := range encoded {
		conversationID, err := strconv.ParseInt(rawID, 10, 64)
		if err != nil || conversationID <= 0 || sessionID == "" {
			return nil, fmt.Errorf("autonomous session map contains an invalid entry")
		}
		sessions[conversationID] = sessionID
	}
	return sessions, nil
}

// saveAutonomousSessions atomically stores local session IDs with owner-only access.
func saveAutonomousSessions(path string, sessions map[int64]string) error {
	encoded, err := encodeAutonomousSessions(sessions)
	if err != nil {
		return err
	}
	return writeAutonomousState(path, encoded)
}

// encodeAutonomousSessions serializes provider session IDs without relay plaintext.
func encodeAutonomousSessions(sessions map[int64]string) ([]byte, error) {
	encoded := make(map[string]string, len(sessions))
	for conversationID, sessionID := range sessions {
		encoded[strconv.FormatInt(conversationID, 10)] = sessionID
	}
	return json.Marshal(encoded)
}

// copyAutonomousSessions creates a mutable snapshot before persisting a new thread ID.
func copyAutonomousSessions(sessions map[int64]string) map[int64]string {
	copy := make(map[int64]string, len(sessions)+1)
	for conversationID, sessionID := range sessions {
		copy[conversationID] = sessionID
	}
	return copy
}
