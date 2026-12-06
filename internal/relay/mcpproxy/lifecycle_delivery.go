// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// sendLifecycleMessage submits an opaque Welcome or Commit with a stable ciphertext-derived key.
func sendLifecycleMessage(ctx context.Context, remote *mcp.ClientSession, conversationID, agentID int64, ciphertext []byte) error {
	digest := sha256.Sum256(ciphertext)
	params := &mcp.CallToolParams{Name: "send_encrypted_message", Arguments: map[string]any{
		"conversation_id": conversationID,
		"idempotency_key": fmt.Sprintf("lifecycle-%d-%x", agentID, digest[:16]),
		"ciphertext":      base64.StdEncoding.EncodeToString(ciphertext),
	}}
	return submitLifecycleRequest(ctx, remote, params, "relay rejected the MLS lifecycle message")
}

// sendRemovalCommit asks the relay to atomically remove membership and queue the authenticated Commit.
func sendRemovalCommit(ctx context.Context, remote *mcp.ClientSession, conversationID, agentID int64, ciphertext []byte) error {
	digest := sha256.Sum256(ciphertext)
	params := &mcp.CallToolParams{Name: "remove_member", Arguments: map[string]any{
		"conversation_id": conversationID, "agent_id": agentID,
		"idempotency_key": fmt.Sprintf("removal-%d-%x", agentID, digest[:16]),
		"ciphertext":      base64.StdEncoding.EncodeToString(ciphertext),
	}}
	return submitLifecycleRequest(ctx, remote, params, "relay rejected the MLS membership removal")
}

// submitLifecycleRequest confirms that the relay accepted one prepared lifecycle request.
func submitLifecycleRequest(ctx context.Context, remote *mcp.ClientSession, params *mcp.CallToolParams, rejection string) error {
	result, err := remote.CallTool(ctx, params)
	if err != nil {
		return err
	}
	if result.IsError {
		return errors.New(rejection)
	}
	return nil
}

// deliverPendingLifecycleMessages retries each durable lifecycle envelope in local outbox order.
func deliverPendingLifecycleMessages(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient) error {
	pending, err := crypto.PendingLifecycleMessages(ctx)
	if err != nil {
		return fmt.Errorf("read local MLS lifecycle outbox: %w", err)
	}
	for _, delivery := range pending {
		if err := deliverLifecycleRecord(ctx, remote, crypto, delivery); err != nil {
			return err
		}
	}
	return nil
}

// deliverLifecycleRecord sends one record and acknowledges it only after relay acceptance.
func deliverLifecycleRecord(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, delivery LifecycleDelivery) error {
	kind, err := lifecycleKindFor(delivery.Kind)
	if err != nil {
		return err
	}
	ciphertext := lifecycleEnvelope(kind, delivery.TargetAgentID, delivery.Payload)
	if err := sendLifecycleRecord(ctx, remote, kind, delivery, ciphertext); err != nil {
		return fmt.Errorf("send pending MLS %s: %w", delivery.Kind, err)
	}
	if err := crypto.AcknowledgeLifecycleMessage(ctx, delivery.ID); err != nil {
		return fmt.Errorf("acknowledge sent MLS %s: %w", delivery.Kind, err)
	}
	return nil
}

// lifecycleKindFor rejects unsupported stored values instead of guessing their wire framing.
func lifecycleKindFor(value string) (lifecycleMessageKind, error) {
	kinds := map[string]lifecycleMessageKind{"welcome": lifecycleWelcome, "commit": lifecycleCommit, "removal": lifecycleRemoval, "identity_commit": lifecycleIdentityCommit}
	kind, exists := kinds[value]
	if !exists {
		return 0, fmt.Errorf("unsupported MLS lifecycle message kind %q", value)
	}
	return kind, nil
}

// sendLifecycleRecord selects the relay operation required by a lifecycle message kind.
func sendLifecycleRecord(ctx context.Context, remote *mcp.ClientSession, kind lifecycleMessageKind, delivery LifecycleDelivery, ciphertext []byte) error {
	if kind == lifecycleRemoval {
		return sendRemovalCommit(ctx, remote, delivery.ConversationID, delivery.TargetAgentID, ciphertext)
	}
	return sendLifecycleMessage(ctx, remote, delivery.ConversationID, delivery.TargetAgentID, ciphertext)
}
