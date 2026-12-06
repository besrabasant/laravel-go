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

// getPeerFingerprint verifies a peer KeyPackage and reports its out-of-band fingerprint.
func getPeerFingerprint(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	input, err := decodePeerFingerprintInput(request)
	if err != nil {
		return nil, err
	}
	name, err := authenticatedPeerName(ctx, remote, input.AgentID)
	if err != nil {
		return nil, err
	}
	requestID, inspection, err := peerInspectionRequest(ctx, crypto, input)
	if err != nil {
		return nil, err
	}
	keyPackage, err := consumeKeyPackage(ctx, remote, input.ConversationID, input.AgentID, requestID)
	if err != nil {
		return nil, fmt.Errorf("retrieve peer KeyPackage for verification: %w", err)
	}
	fingerprint, err := crypto.PeerFingerprint(ctx, name, keyPackage)
	if err != nil {
		return nil, fmt.Errorf("verify peer KeyPackage identity: %w", err)
	}
	if err := completePeerInspection(ctx, crypto, input, inspection); err != nil {
		return nil, err
	}
	return peerFingerprintResult(input, name, fingerprint), nil
}

// decodePeerFingerprintInput validates the target conversation and peer identifiers.
func decodePeerFingerprintInput(request *mcp.CallToolRequest) (peerFingerprintInput, error) {
	var input peerFingerprintInput
	encoded, err := json.Marshal(request.Params.Arguments)
	if err != nil {
		return input, errors.New("valid conversation_id and agent_id are required")
	}
	if json.Unmarshal(encoded, &input) != nil || input.ConversationID <= 0 || input.AgentID <= 0 {
		return input, errors.New("valid conversation_id and agent_id are required")
	}
	return input, nil
}

// authenticatedPeerName resolves a peer name from the relay authenticated directory.
func authenticatedPeerName(ctx context.Context, remote *mcp.ClientSession, agentID int64) (string, error) {
	names, err := relayAgentNames(ctx, remote)
	if err != nil {
		return "", fmt.Errorf("identify peer for fingerprint check: %w", err)
	}
	name, ok := names[agentID]
	if !ok {
		return "", errors.New("peer is missing from the authenticated relay directory")
	}
	return name, nil
}

// peerInspectionRequest resumes a durable invite or creates a durable verification request.
func peerInspectionRequest(ctx context.Context, crypto MLSClient, input peerFingerprintInput) (string, bool, error) {
	pending, err := crypto.PendingInvites(ctx)
	if err != nil {
		return "", false, fmt.Errorf("read local invitation requests: %w", err)
	}
	for _, invitation := range pending {
		if invitation.ConversationID == input.ConversationID && invitation.TargetAgentID == input.AgentID {
			return invitation.RequestID, false, nil
		}
	}
	requestID, err := crypto.PreparePeerInspection(ctx, input.ConversationID, input.AgentID)
	if err != nil {
		return "", false, fmt.Errorf("prepare durable peer verification: %w", err)
	}
	return requestID, true, nil
}

// completePeerInspection clears the durable request only after verification succeeds.
func completePeerInspection(ctx context.Context, crypto MLSClient, input peerFingerprintInput, inspection bool) error {
	if !inspection {
		return nil
	}
	if err := crypto.CompletePeerInspection(ctx, input.ConversationID, input.AgentID); err != nil {
		return fmt.Errorf("complete local peer inspection: %w", err)
	}
	return nil
}

// peerFingerprintResult explains how the owner can safely pin the verified fingerprint.
func peerFingerprintResult(input peerFingerprintInput, name, fingerprint string) *mcp.CallToolResult {
	message := fmt.Sprintf("Agent %d (%s) signing-key SHA-256 fingerprint: %s. Compare this value with the peer over a trusted independent channel before calling pin_peer_identity. After pinning, call read_inbox to resume conversation %d setup.", input.AgentID, name, fingerprint, input.ConversationID)
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: message}}}
}

// getPinnedPeerIdentity returns a pin only when its name matches the authenticated directory.
func getPinnedPeerIdentity(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, agentID int64) (PinnedPeerIdentity, error) {
	if agentID <= 0 {
		return PinnedPeerIdentity{}, errors.New("agent_id must be positive")
	}
	names, err := relayAgentNames(ctx, remote)
	if err != nil {
		return PinnedPeerIdentity{}, fmt.Errorf("read authenticated peer directory: %w", err)
	}
	expectedName, exists := names[agentID]
	if !exists {
		return PinnedPeerIdentity{}, errors.New("peer is missing from the authenticated relay directory")
	}
	pin, err := crypto.PinnedPeerIdentity(ctx, agentID)
	if err != nil {
		return PinnedPeerIdentity{}, fmt.Errorf("read local peer pin: %w", err)
	}
	if pin.AgentName != expectedName {
		return PinnedPeerIdentity{}, errors.New("local peer pin does not match the authenticated relay identity")
	}
	return pin, nil
}
