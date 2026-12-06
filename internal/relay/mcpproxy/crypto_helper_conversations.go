// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
)

// PrepareInvite persists a request ID before a one-time KeyPackage is consumed remotely.
func (helper CryptoHelper) PrepareInvite(ctx context.Context, conversationID, targetAgentID int64) (string, bool, error) {
	arguments := []string{"invite-prepare", helper.InstallationID, helper.DatabasePath, strconv.FormatInt(conversationID, 10), strconv.FormatInt(targetAgentID, 10)}
	output, err := helper.runRaw(ctx, arguments, nil)
	if err != nil {
		return "", false, err
	}
	var operation struct {
		RequestID string `json:"request_id"`
		Completed bool   `json:"completed"`
	}
	if err := json.Unmarshal(output, &operation); err != nil || len(operation.RequestID) != 64 {
		return "", false, errors.New("local MLS helper returned an invalid invitation operation")
	}
	if _, err := hex.DecodeString(operation.RequestID); err != nil {
		return "", false, errors.New("local MLS helper returned an invalid invitation request ID")
	}
	return operation.RequestID, operation.Completed, nil
}

// Invite validates the peer identity and commits group state with its durable Welcome outbox.

// Invite validates the peer identity and commits group state with its durable Welcome outbox.
func (helper CryptoHelper) Invite(ctx context.Context, conversationID, targetAgentID int64, requestID, expectedAgentName string, keyPackage []byte) error {
	arguments := []string{"invite-stdin", helper.InstallationID, helper.AgentIdentity, helper.DatabasePath, strconv.FormatInt(conversationID, 10), strconv.FormatInt(targetAgentID, 10), requestID, expectedAgentName}
	output, err := helper.runRaw(ctx, arguments, keyPackage)
	if err != nil {
		return err
	}
	var result struct {
		Queued    bool `json:"queued"`
		Completed bool `json:"completed"`
	}
	if err := json.Unmarshal(output, &result); err != nil {
		return fmt.Errorf("decode local MLS invitation result: %w", err)
	}
	if !result.Queued && !result.Completed {
		return errors.New("local MLS helper did not queue the invitation")
	}
	return nil
}

// RemoveMember creates a local MLS removal Commit after checking the pinned peer identity.

// RemoveMember creates a local MLS removal Commit after checking the pinned peer identity.
func (helper CryptoHelper) RemoveMember(ctx context.Context, conversationID, targetAgentID int64, expectedAgentName string) error {
	arguments := []string{"remove-member-prepare", helper.InstallationID, helper.AgentIdentity, helper.DatabasePath, strconv.FormatInt(conversationID, 10), strconv.FormatInt(targetAgentID, 10), expectedAgentName}
	_, err := helper.runRaw(ctx, arguments, nil)
	return err
}

// PeerFingerprint verifies the credential name and returns the KeyPackage signing-key digest.

// PendingInvites returns the local invitation journal used to resume setup after reconnect.
func (helper CryptoHelper) PendingInvites(ctx context.Context) ([]PendingInvitation, error) {
	output, err := helper.runRaw(ctx, []string{"invite-list", helper.InstallationID, helper.DatabasePath}, nil)
	if err != nil {
		return nil, err
	}
	return decodePendingInvitations(output)
}

// pendingInvitationRecord mirrors one durable local invite intent.

// pendingInvitationRecord mirrors one durable local invite intent.
type pendingInvitationRecord struct {
	RequestID      string `json:"request_id"`
	ConversationID int64  `json:"conversation_id"`
	TargetAgentID  int64  `json:"target_agent_id"`
}

// decodePendingInvitations validates persisted intent before requesting replacement packages.

// decodePendingInvitations validates persisted intent before requesting replacement packages.
func decodePendingInvitations(output []byte) ([]PendingInvitation, error) {
	var pending []pendingInvitationRecord
	if err := json.Unmarshal(output, &pending); err != nil {
		return nil, fmt.Errorf("decode pending MLS invitations: %w", err)
	}
	result := make([]PendingInvitation, 0, len(pending))
	for _, item := range pending {
		if err := validatePendingInvitation(item); err != nil {
			return nil, err
		}
		result = append(result, PendingInvitation{RequestID: item.RequestID, ConversationID: item.ConversationID, TargetAgentID: item.TargetAgentID})
	}
	return result, nil
}

// validatePendingInvitation rejects malformed IDs before local state can be changed.

// validatePendingInvitation rejects malformed IDs before local state can be changed.
func validatePendingInvitation(item pendingInvitationRecord) error {
	if item.ConversationID <= 0 || item.TargetAgentID <= 0 || len(item.RequestID) != 64 {
		return errors.New("local MLS helper returned an invalid pending invitation")
	}
	if _, err := hex.DecodeString(item.RequestID); err != nil {
		return errors.New("local MLS helper returned an invalid invitation request ID")
	}
	return nil
}

// JoinWelcome applies the recipient's Welcome locally before the relay message is acknowledged.

// JoinWelcome applies the recipient's Welcome locally before the relay message is acknowledged.
func (helper CryptoHelper) JoinWelcome(ctx context.Context, conversationID, messageID int64, welcome []byte) error {
	arguments := []string{"join-welcome-stdin", helper.InstallationID, helper.AgentIdentity, helper.DatabasePath, strconv.FormatInt(conversationID, 10), strconv.FormatInt(messageID, 10)}
	_, err := helper.runRaw(ctx, arguments, welcome)
	return err
}

// ProcessCommit authenticates and merges a received MLS Commit into local group state.

// ProcessCommit authenticates and merges a received MLS Commit into local group state.
func (helper CryptoHelper) ProcessCommit(ctx context.Context, conversationID, messageID int64, commit []byte) error {
	arguments := []string{"process-commit-stdin", helper.InstallationID, helper.AgentIdentity, helper.DatabasePath, strconv.FormatInt(conversationID, 10), strconv.FormatInt(messageID, 10)}
	_, err := helper.runRaw(ctx, arguments, commit)
	return err
}
