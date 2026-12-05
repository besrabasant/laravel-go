// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"encoding/json"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// autonomousMessage carries only the identifiers and security protocol needed to wake a client.
type autonomousMessage struct {
	ID             int64  `json:"id"`               // Relay delivery ID used for deduplication.
	ConversationID int64  `json:"conversation_id"`  // Secure conversation context for the agent turn.
	Protocol       string `json:"protocol_version"` // Prevents dispatching plaintext or lifecycle events.
}

// autonomousMessages extracts message metadata from the secure inbox result.
func autonomousMessages(result *mcp.CallToolResult) []autonomousMessage {
	encoded, err := json.Marshal(result.StructuredContent)
	if err != nil {
		return nil
	}
	var output struct {
		Messages []autonomousMessage `json:"messages"`
	}
	if json.Unmarshal(encoded, &output) != nil {
		return nil
	}
	return output.Messages
}

// autonomousMessageReady rejects invalid IDs and applies a retry deadline.
func autonomousMessageReady(message autonomousMessage, seen map[int64]time.Time) bool {
	if message.ID <= 0 || message.ConversationID <= 0 {
		return false
	}
	nextAttempt, attempted := seen[message.ID]
	return !attempted || time.Now().After(nextAttempt)
}

// pruneAutonomousState removes retry records for messages no longer in the inbox.
func pruneAutonomousState(seen map[int64]time.Time, messages []autonomousMessage) {
	pending := make(map[int64]bool, len(messages))
	for _, message := range messages {
		pending[message.ID] = true
	}
	for messageID := range seen {
		if !pending[messageID] {
			delete(seen, messageID)
		}
	}
}
