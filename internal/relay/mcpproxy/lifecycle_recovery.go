// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// lifecycleEnvelope adds routing metadata to an already encrypted MLS lifecycle payload.
func lifecycleEnvelope(kind lifecycleMessageKind, targetAgentID int64, payload []byte) []byte {
	prefix := kind.prefix()
	if len(prefix) != 4 || targetAgentID <= 0 || len(payload) == 0 {
		return nil
	}
	envelope := make([]byte, 12, 12+len(payload))
	copy(envelope, prefix)
	for index := range 8 {
		envelope[4+index] = byte(uint64(targetAgentID) >> (56 - 8*index))
	}
	return append(envelope, payload...)
}

// lifecycleTarget extracts the intended installation and leaves the MLS ciphertext untouched.
func lifecycleTarget(envelope []byte) (int64, []byte, bool) {
	if len(envelope) < 13 {
		return 0, nil, false
	}
	var target uint64
	for _, value := range envelope[4:12] {
		target = target<<8 | uint64(value)
	}
	if target == 0 {
		return 0, nil, false
	}
	return int64(target), envelope[12:], true
}

// consumeKeyPackage retrieves one package using the invitation's durable idempotency key.
func consumeKeyPackage(ctx context.Context, remote *mcp.ClientSession, conversationID, agentID int64, requestID string) ([]byte, error) {
	result, err := remote.CallTool(ctx, &mcp.CallToolParams{
		Name:      "consume_key_package",
		Arguments: map[string]any{"conversation_id": conversationID, "agent_id": agentID, "request_id": requestID},
	})
	if err != nil {
		return nil, err
	}
	if result.IsError {
		return nil, remoteToolError(result, "relay refused the recipient KeyPackage request")
	}
	return decodeKeyPackageResult(result)
}

// decodeKeyPackageResult validates the relay's one-time public KeyPackage response.
func decodeKeyPackageResult(result *mcp.CallToolResult) ([]byte, error) {
	encoded, err := json.Marshal(result.StructuredContent)
	if err != nil {
		return nil, fmt.Errorf("decode recipient KeyPackage: %w", err)
	}
	return decodeKeyPackageResponse(encoded)
}

// decodeKeyPackageResponse validates base64 KeyPackage data from the relay response.
func decodeKeyPackageResponse(encoded []byte) ([]byte, error) {
	var output struct {
		KeyPackage string `json:"key_package"`
	}
	if err := json.Unmarshal(encoded, &output); err != nil {
		return nil, fmt.Errorf("decode recipient KeyPackage: %w", err)
	}
	keyPackage, err := base64.StdEncoding.DecodeString(output.KeyPackage)
	if err != nil || len(keyPackage) == 0 {
		return nil, errors.New("relay returned an invalid recipient KeyPackage")
	}
	return keyPackage, nil
}

// remoteToolError preserves a safe diagnostic returned by an authenticated relay tool.
func remoteToolError(result *mcp.CallToolResult, fallback string) error {
	for _, content := range result.Content {
		if text, ok := content.(*mcp.TextContent); ok && strings.TrimSpace(text.Text) != "" {
			return fmt.Errorf("%s: %s", fallback, strings.TrimSpace(text.Text))
		}
	}
	return errors.New(fallback)
}

// refreshKeyPackage replaces this installation's unused public KeyPackage at the relay.
func refreshKeyPackage(ctx context.Context, remote *mcp.ClientSession, helper MLSClient) error {
	keyPackage, err := helper.CreateKeyPackage(ctx)
	if err != nil {
		return fmt.Errorf("create local MLS KeyPackage: %w", err)
	}
	return replaceRemoteKeyPackage(ctx, remote, keyPackage)
}

// replaceRemoteKeyPackage publishes one fresh package and surfaces authenticated relay errors.
func replaceRemoteKeyPackage(ctx context.Context, remote *mcp.ClientSession, keyPackage []byte) error {
	result, err := remote.CallTool(ctx, &mcp.CallToolParams{Name: "replace_key_package", Arguments: map[string]string{"key_package": base64.StdEncoding.EncodeToString(keyPackage)}})
	if err != nil {
		return fmt.Errorf("replace relay MLS KeyPackage: %w", err)
	}
	if result.IsError {
		return remoteToolError(result, "relay refused the refreshed MLS KeyPackage")
	}
	return nil
}

// refreshKeyPackagesWhileConnected refreshes public packages and retries transient failures.
func refreshKeyPackagesWhileConnected(ctx context.Context, remote *mcp.ClientSession, helper MLSClient, retrySoon bool) {
	interval := keyPackageRefreshInterval
	if retrySoon {
		interval = keyPackageRefreshRetryInterval
	}
	for {
		nextInterval, keepRunning := waitForKeyPackageRefresh(ctx, remote, helper, interval)
		if !keepRunning {
			return
		}
		interval = nextInterval
	}
}

// waitForKeyPackageRefresh sleeps until cancellation or performs one bounded refresh attempt.
func waitForKeyPackageRefresh(ctx context.Context, remote *mcp.ClientSession, helper MLSClient, interval time.Duration) (time.Duration, bool) {
	timer := time.NewTimer(interval)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return interval, false
	case <-timer.C:
		return attemptKeyPackageRefresh(ctx, remote, helper)
	}
}

// attemptKeyPackageRefresh bounds one request and chooses a retry interval from its outcome.
func attemptKeyPackageRefresh(ctx context.Context, remote *mcp.ClientSession, helper MLSClient) (time.Duration, bool) {
	refreshContext, cancel := context.WithTimeout(ctx, keyPackageRefreshTimeout)
	defer cancel()
	err := refreshKeyPackage(refreshContext, remote, helper)
	if err != nil && ctx.Err() == nil {
		slog.Warn("refresh relay MLS KeyPackage", "error", err)
		return keyPackageRefreshRetryInterval, true
	}
	return keyPackageRefreshInterval, ctx.Err() == nil
}

// recoverPendingInvitations resumes local invitation intents before polling or creating a group.
func recoverPendingInvitations(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient) error {
	pending, names, err := pendingInvitationRecoveryState(ctx, remote, crypto)
	if err != nil {
		return fmt.Errorf("list pending local MLS invitations: %w", err)
	}
	for _, invitation := range pending {
		if err := recoverPendingInvitation(ctx, remote, crypto, names, invitation); err != nil {
			return err
		}
	}
	return deliverPendingLifecycleMessages(ctx, remote, crypto)
}

// pendingInvitationRecoveryState reads durable invites and resolves recipient names once.
func pendingInvitationRecoveryState(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient) ([]PendingInvitation, map[int64]string, error) {
	pending, err := crypto.PendingInvites(ctx)
	if err != nil || len(pending) == 0 {
		return pending, nil, err
	}
	names, err := relayAgentNames(ctx, remote)
	if err != nil {
		return nil, nil, fmt.Errorf("read relay recipient identities for recovery: %w", err)
	}
	return pending, names, nil
}

// recoverPendingInvitation keeps its request ID stable while retrying the recipient's package.
func recoverPendingInvitation(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, names map[int64]string, invitation PendingInvitation) error {
	name, exists := names[invitation.TargetAgentID]
	if !exists {
		return fmt.Errorf("pending MLS invitation target %d is missing from the relay agent directory", invitation.TargetAgentID)
	}
	keyPackage, err := consumeKeyPackage(ctx, remote, invitation.ConversationID, invitation.TargetAgentID, invitation.RequestID)
	if err != nil {
		return fmt.Errorf("recover KeyPackage for invitation %s: %w", invitation.RequestID, err)
	}
	if err := crypto.Invite(ctx, invitation.ConversationID, invitation.TargetAgentID, invitation.RequestID, name, keyPackage); err != nil {
		return fmt.Errorf("complete local MLS invitation %s: %w", invitation.RequestID, err)
	}
	return nil
}
