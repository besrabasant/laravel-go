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

// createSecureConversation establishes encrypted state and durable invitations after relay creation.
func createSecureConversation(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if err := recoverPendingInvitations(ctx, remote, crypto); err != nil {
		return nil, fmt.Errorf("resume a pending MLS invitation: %w", err)
	}
	result, err := forwardConversationCreation(ctx, remote, request)
	if err != nil || result == nil || result.IsError {
		return result, err
	}
	return establishConversationFromResult(ctx, remote, crypto, result, request)
}

// establishConversationFromResult creates the authenticated MLS group for a relay conversation.
func establishConversationFromResult(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, result *mcp.CallToolResult, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	conversationID, agentIDs, err := decodeSecureConversationRequest(result, request)
	if err != nil {
		return toolFailure(result, err), nil
	}
	if err := establishSecureGroup(ctx, remote, crypto, conversationID, agentIDs); err != nil {
		return toolFailure(result, err), nil
	}
	return result, nil
}

// forwardConversationCreation preserves the original relay request before local MLS work begins.
func forwardConversationCreation(ctx context.Context, remote *mcp.ClientSession, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return remote.CallTool(ctx, &mcp.CallToolParams{
		Name: request.Params.Name, Arguments: request.Params.Arguments, Meta: request.Params.Meta,
		InputResponses: request.Params.InputResponses, RequestState: request.Params.RequestState,
	})
}

// decodeSecureConversationRequest validates relay-created group identity and requested members.
func decodeSecureConversationRequest(result *mcp.CallToolResult, request *mcp.CallToolRequest) (int64, []int64, error) {
	conversationID, err := decodeCreatedConversationID(result.StructuredContent)
	if err != nil {
		return 0, nil, err
	}
	agentIDs, err := decodeRequestedAgentIDs(request.Params.Arguments)
	if err != nil {
		return 0, nil, err
	}
	return conversationID, agentIDs, nil
}

// decodeCreatedConversationID extracts a positive relay-assigned conversation ID.
func decodeCreatedConversationID(value any) (int64, error) {
	var conversation struct {
		ID int64 `json:"id"`
	}
	conversationBytes, err := json.Marshal(value)
	if err != nil || json.Unmarshal(conversationBytes, &conversation) != nil || conversation.ID <= 0 {
		return 0, errors.New("relay returned an invalid conversation ID")
	}
	return conversation.ID, nil
}

// decodeRequestedAgentIDs requires at least one requested secure group participant.
func decodeRequestedAgentIDs(value any) ([]int64, error) {
	var members struct {
		AgentIDs []int64 `json:"agent_ids"`
	}
	memberBytes, err := json.Marshal(value)
	if err != nil || json.Unmarshal(memberBytes, &members) != nil || len(members.AgentIDs) == 0 {
		return nil, errors.New("secure conversation requires at least one valid agent_id")
	}
	return members.AgentIDs, nil
}

// establishSecureGroup verifies recipient names and persists every invitation before delivery.
func establishSecureGroup(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, conversationID int64, agentIDs []int64) error {
	names, err := relayAgentNames(ctx, remote)
	if err != nil {
		return fmt.Errorf("verify relay recipient identities: %w", err)
	}
	for _, agentID := range agentIDs {
		if err := establishSecureInvitation(ctx, remote, crypto, names, conversationID, agentID); err != nil {
			return err
		}
	}
	return deliverPendingLifecycleMessages(ctx, remote, crypto)
}

// establishSecureInvitation reuses a completed invite or creates the member's durable Welcome.
func establishSecureInvitation(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, names map[int64]string, conversationID, agentID int64) error {
	name, exists := names[agentID]
	if agentID <= 0 || !exists {
		return errors.New("relay recipient is missing from the authenticated agent directory")
	}
	requestID, completed, err := crypto.PrepareInvite(ctx, conversationID, agentID)
	if err != nil || completed {
		return err
	}
	keyPackage, err := consumeKeyPackage(ctx, remote, conversationID, agentID, requestID)
	if err != nil {
		return fmt.Errorf("retrieve recipient MLS KeyPackage: %w", err)
	}
	return crypto.Invite(ctx, conversationID, agentID, requestID, name, keyPackage)
}
