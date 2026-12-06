// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// removeSecureMember delivers a creator-authorized MLS removal before reporting success.
func removeSecureMember(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	input, err := decodeMemberRemovalRequest(request)
	if err != nil {
		return nil, err
	}
	return processSecureMemberRemoval(ctx, remote, crypto, input)
}

type memberRemovalInput struct {
	// ConversationID selects the MLS group whose membership changes.
	ConversationID int64 `json:"conversation_id"`
	// AgentID identifies the member to remove from that group.
	AgentID int64 `json:"agent_id"`
}

// decodeMemberRemovalRequest validates both IDs before local MLS state can change.
func decodeMemberRemovalRequest(request *mcp.CallToolRequest) (memberRemovalInput, error) {
	var input memberRemovalInput
	encoded, err := json.Marshal(request.Params.Arguments)
	if err != nil || json.Unmarshal(encoded, &input) != nil || input.ConversationID <= 0 || input.AgentID <= 0 {
		return memberRemovalInput{}, errors.New("valid conversation_id and agent_id are required")
	}
	return input, nil
}

// processSecureMemberRemoval retries durable state or creates and delivers a new removal Commit.
func processSecureMemberRemoval(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, input memberRemovalInput) (*mcp.CallToolResult, error) {
	result, handled, err := retryOrPrepareRemoval(ctx, remote, crypto, input)
	if handled || err != nil {
		return result, err
	}
	return createAndDeliverRemoval(ctx, remote, crypto, input)
}

// retryOrPrepareRemoval prevents a retried request from generating a second Commit.
func retryOrPrepareRemoval(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, input memberRemovalInput) (*mcp.CallToolResult, bool, error) {
	pending, err := crypto.PendingLifecycleMessages(ctx)
	if err != nil {
		return nil, false, fmt.Errorf("read pending MLS lifecycle changes: %w", err)
	}
	if containsPendingRemoval(pending, input.ConversationID, input.AgentID) {
		result, err := retryPendingRemoval(ctx, remote, crypto)
		return result, true, err
	}
	if err := deliverEarlierLifecycleChanges(ctx, remote, crypto, len(pending)); err != nil {
		return nil, false, err
	}
	return nil, false, nil
}

// deliverEarlierLifecycleChanges preserves MLS epoch order before starting a removal.
func deliverEarlierLifecycleChanges(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, pendingCount int) error {
	if pendingCount == 0 {
		return nil
	}
	if err := deliverPendingLifecycleMessages(ctx, remote, crypto); err != nil {
		return fmt.Errorf("deliver earlier MLS group changes before removal: %w", err)
	}
	return nil
}

// createAndDeliverRemoval commits one authenticated member removal and awaits relay durability.
func createAndDeliverRemoval(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, input memberRemovalInput) (*mcp.CallToolResult, error) {
	name, err := authenticatedRemovalTargetName(ctx, remote, input.AgentID)
	if err != nil {
		return nil, err
	}
	if err := crypto.RemoveMember(ctx, input.ConversationID, input.AgentID, name); err != nil {
		return nil, fmt.Errorf("create local MLS removal Commit: %w", err)
	}
	if err := deliverPendingLifecycleMessages(ctx, remote, crypto); err != nil {
		return nil, fmt.Errorf("deliver durable MLS membership change: %w", err)
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "Member removed after the MLS Commit was durably accepted by the relay."}}}, nil
}

// retryPendingRemoval sends the already committed removal without advancing group state again.
func retryPendingRemoval(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient) (*mcp.CallToolResult, error) {
	if err := deliverPendingLifecycleMessages(ctx, remote, crypto); err != nil {
		return nil, fmt.Errorf("retry durable MLS member removal: %w", err)
	}
	return memberRemovalResult("Member removal was already committed locally and has now been durably accepted by the relay."), nil
}

// authenticatedRemovalTargetName resolves the removal target through the authenticated directory.
func authenticatedRemovalTargetName(ctx context.Context, remote *mcp.ClientSession, agentID int64) (string, error) {
	names, err := relayAgentNames(ctx, remote)
	if err != nil {
		return "", fmt.Errorf("identify MLS removal target: %w", err)
	}
	name, exists := names[agentID]
	if !exists {
		return "", errors.New("removal target is missing from the authenticated agent directory")
	}
	return name, nil
}

// memberRemovalResult returns the user-facing result after durable relay acceptance.
func memberRemovalResult(message string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: message}}}
}

// containsPendingRemoval detects a locally committed removal that must be retried, not regenerated.
func containsPendingRemoval(deliveries []LifecycleDelivery, conversationID, targetAgentID int64) bool {
	for _, delivery := range deliveries {
		if delivery.Kind == "removal" && delivery.ConversationID == conversationID && delivery.TargetAgentID == targetAgentID {
			return true
		}
	}
	return false
}

// rotateMyIdentity updates all indexed MLS groups and retires the prior signer after delivery.
func rotateMyIdentity(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient) (*mcp.CallToolResult, error) {
	rotation, err := prepareIdentityRotation(ctx, remote, crypto)
	if err != nil {
		return nil, err
	}
	return publishIdentityRotation(ctx, remote, crypto, rotation)
}

// prepareIdentityRotation drains prior traffic before generating new MLS Commits.
func prepareIdentityRotation(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient) (IdentityRotation, error) {
	if err := flushApplicationOutbox(ctx, remote, crypto); err != nil {
		return IdentityRotation{}, fmt.Errorf("deliver earlier encrypted messages before identity rotation: %w", err)
	}
	pending, err := crypto.PendingLifecycleMessages(ctx)
	if err != nil {
		return IdentityRotation{}, fmt.Errorf("inspect pending MLS changes before identity rotation: %w", err)
	}
	rotation, err := crypto.RotateIdentity(ctx)
	return retryIdentityRotation(ctx, remote, crypto, pending, rotation, err)
}

// retryIdentityRotation delivers prior Commits once before resuming a journaled rotation.
func retryIdentityRotation(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, pending []LifecycleDelivery, rotation IdentityRotation, rotationErr error) (IdentityRotation, error) {
	if rotationErr == nil {
		return rotation, rotationErr
	}
	if len(pending) == 0 {
		return IdentityRotation{}, fmt.Errorf("rotate local MLS identity: %w", rotationErr)
	}
	return deliverAndRetryIdentityRotation(ctx, remote, crypto)
}

// deliverAndRetryIdentityRotation commits earlier outbox entries before retrying rotation.
func deliverAndRetryIdentityRotation(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient) (IdentityRotation, error) {
	if err := deliverPendingLifecycleMessages(ctx, remote, crypto); err != nil {
		return IdentityRotation{}, fmt.Errorf("deliver earlier MLS changes before identity rotation: %w", err)
	}
	rotation, err := crypto.RotateIdentity(ctx)
	if err != nil {
		return IdentityRotation{}, fmt.Errorf("rotate local MLS identity after delivering earlier changes: %w", err)
	}
	return rotation, nil
}

// publishIdentityRotation distributes the replacement package and all group Commits before retirement.
func publishIdentityRotation(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, rotation IdentityRotation) (*mcp.CallToolResult, error) {
	if err := refreshKeyPackage(ctx, remote, crypto); err != nil {
		return nil, fmt.Errorf("publish replacement MLS KeyPackage: %w", err)
	}
	if err := deliverPendingLifecycleMessages(ctx, remote, crypto); err != nil {
		return nil, fmt.Errorf("deliver MLS identity update Commits: %w", err)
	}
	if err := crypto.CompleteIdentityRotation(ctx, rotation.RotationID); err != nil {
		return nil, fmt.Errorf("retire prior MLS signing key: %w", err)
	}
	message := fmt.Sprintf("Identity rotated. New signing-key fingerprint: %s. Updated MLS groups: %d. Share the fingerprint with each peer over a trusted independent channel; peers must verify it and rotate their pinned identity.", rotation.Fingerprint, rotation.UpdatedGroups)
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: message}}}, nil
}
