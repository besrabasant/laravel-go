// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// recoverMissedCommit authenticates and applies a targeted Commit before acknowledging its message.
func recoverMissedCommit(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, input recoverMissedCommitInput) (*mcp.CallToolResult, error) {
	if input.ConversationID <= 0 || input.MessageID <= 0 {
		return nil, errors.New("conversation_id and message_id must be positive")
	}
	ownAgentID, err := authenticatedAgentID(ctx, remote)
	if err != nil {
		return nil, fmt.Errorf("identify this relay agent: %w", err)
	}
	message, err := findConversationMessage(ctx, remote, input.ConversationID, input.MessageID)
	if err != nil {
		return nil, err
	}
	payload, err := validateRecoveredCommit(message, input, ownAgentID)
	if err != nil {
		return nil, err
	}
	if err := applyAndAcknowledgeRecoveredCommit(ctx, remote, crypto, input, payload); err != nil {
		return nil, err
	}
	return recoveredCommitResult(input), nil
}

// recoveredConversationMessage is the minimal relay history needed to validate a missed Commit.

// recoveredConversationMessage is the minimal relay history needed to validate a missed Commit.
type recoveredConversationMessage struct {
	// ID is the relay's immutable message identifier.
	ID int64 `json:"id"`
	// ConversationID must match the requested MLS group.
	ConversationID int64 `json:"conversation_id"`
	// SenderID excludes this installation's own outbound history.
	SenderID int64 `json:"sender_id"`
	// Protocol is checked before treating the payload as an MLS record.
	Protocol string `json:"protocol_version"`
	// Ciphertext remains opaque until the local MLS helper applies the Commit.
	Ciphertext string `json:"ciphertext"`
}

// conversationHistoryPage carries pagination state while searching for one exact relay message.

// conversationHistoryPage carries pagination state while searching for one exact relay message.
type conversationHistoryPage struct {
	// Messages contains the current backward-history page.
	Messages []recoveredConversationMessage `json:"messages"`
	// HasMore indicates that an earlier page can be requested.
	HasMore bool `json:"has_more"`
	// NextBeforeID is the relay-provided cursor for the next page.
	NextBeforeID int64 `json:"next_before_id"`
}

// findConversationMessage pages backward and returns only the requested history record.

// findConversationMessage pages backward and returns only the requested history record.
func findConversationMessage(ctx context.Context, remote *mcp.ClientSession, conversationID, messageID int64) (recoveredConversationMessage, error) {
	beforeID := messageID + 1
	for {
		page, err := readConversationHistoryPage(ctx, remote, conversationID, beforeID)
		if err != nil {
			return recoveredConversationMessage{}, err
		}
		for _, message := range page.Messages {
			if message.ID != messageID {
				continue
			}
			return message, nil
		}
		if !page.HasMore || page.NextBeforeID <= 0 || page.NextBeforeID >= beforeID {
			return recoveredConversationMessage{}, errors.New("relay message was not found in the requested conversation")
		}
		beforeID = page.NextBeforeID
	}
}

// readConversationHistoryPage fetches and decodes one relay page without trusting its contents.

// readConversationHistoryPage fetches and decodes one relay page without trusting its contents.
func readConversationHistoryPage(ctx context.Context, remote *mcp.ClientSession, conversationID, beforeID int64) (conversationHistoryPage, error) {
	result, err := remote.CallTool(ctx, &mcp.CallToolParams{Name: "read_conversation", Arguments: map[string]any{"conversation_id": conversationID, "before_id": beforeID, "limit": int64(100)}})
	if err != nil {
		return conversationHistoryPage{}, fmt.Errorf("read encrypted conversation history: %w", err)
	}
	if result == nil || result.IsError || result.StructuredContent == nil {
		return conversationHistoryPage{}, errors.New("relay did not return encrypted conversation history")
	}
	return decodeConversationHistoryPage(result.StructuredContent)
}

// decodeConversationHistoryPage validates the relay response shape before examining ciphertext.

// decodeConversationHistoryPage validates the relay response shape before examining ciphertext.
func decodeConversationHistoryPage(value any) (conversationHistoryPage, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return conversationHistoryPage{}, fmt.Errorf("encode encrypted conversation history: %w", err)
	}
	var page conversationHistoryPage
	if err := json.Unmarshal(encoded, &page); err != nil {
		return conversationHistoryPage{}, fmt.Errorf("decode encrypted conversation history: %w", err)
	}
	return page, nil
}

// validateRecoveredCommit checks peer origin, MLS version, lifecycle kind, and target installation.

// validateRecoveredCommit checks peer origin, MLS version, lifecycle kind, and target installation.
func validateRecoveredCommit(message recoveredConversationMessage, input recoverMissedCommitInput, ownAgentID int64) ([]byte, error) {
	if message.ConversationID != input.ConversationID || message.SenderID <= 0 || message.SenderID == ownAgentID || message.Protocol != "mls-v1" {
		return nil, errors.New("relay message is not a valid peer MLS message in the requested conversation")
	}
	ciphertext, err := base64.StdEncoding.DecodeString(message.Ciphertext)
	if err != nil || len(ciphertext) == 0 {
		return nil, errors.New("relay message has invalid MLS ciphertext")
	}
	return targetedCommitPayload(ciphertext, ownAgentID)
}

// targetedCommitPayload accepts only MLS Commit envelopes addressed to this local agent.

// targetedCommitPayload accepts only MLS Commit envelopes addressed to this local agent.
func targetedCommitPayload(ciphertext []byte, ownAgentID int64) ([]byte, error) {
	commit := bytes.HasPrefix(ciphertext, lifecycleCommit.prefix()) || bytes.HasPrefix(ciphertext, lifecycleIdentityCommit.prefix())
	if !commit {
		return nil, errors.New("relay message is not a recoverable MLS Commit")
	}
	target, payload, valid := lifecycleTarget(ciphertext)
	if !valid || target != ownAgentID {
		return nil, errors.New("MLS Commit was not addressed to this agent")
	}
	return payload, nil
}

// applyAndAcknowledgeRecoveredCommit mutates local epoch state before acknowledging relay delivery.

// applyAndAcknowledgeRecoveredCommit mutates local epoch state before acknowledging relay delivery.
func applyAndAcknowledgeRecoveredCommit(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, input recoverMissedCommitInput, payload []byte) error {
	if err := crypto.ProcessCommit(ctx, input.ConversationID, input.MessageID, payload); err != nil {
		return fmt.Errorf("apply recovered MLS Commit locally: %w", err)
	}
	if err := acknowledgeMessage(ctx, remote, input.MessageID); err != nil {
		return fmt.Errorf("acknowledge recovered MLS Commit: %w", err)
	}
	return nil
}

// recoveredCommitResult reports the exact relay record recovered and acknowledged.

// recoveredCommitResult reports the exact relay record recovered and acknowledged.
func recoveredCommitResult(input recoverMissedCommitInput) *mcp.CallToolResult {
	text := fmt.Sprintf("Recovered and acknowledged MLS Commit message %d in conversation %d.", input.MessageID, input.ConversationID)
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}
