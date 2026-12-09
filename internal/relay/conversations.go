// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relay

import (
	"context"
	"fmt"
	"strings"
)

// RemoveMember stores the owner's removal commit, drops the target from the
// conversation with its pending receipts, then wakes the remaining members
// and reports an activity notice.
func (s *Service) RemoveMember(ctx context.Context, ownerID, conversationID, targetID int64, key, ciphertext string) (Message, error) {
	if ownerID <= 0 || conversationID <= 0 || targetID <= 0 || ownerID == targetID {
		return Message{}, fmt.Errorf("%w: valid owner, conversation, and distinct target are required", ErrInvalid)
	}
	key, err := validateIdempotencyKey(key)
	if err != nil {
		return Message{}, err
	}
	if _, ok := canonicalWire(ciphertext); !ok {
		return Message{}, fmt.Errorf("%w: removal commit must be canonical base64", ErrInvalid)
	}
	message, err := s.memberships.RemoveMember(ctx, Message{ConversationID: conversationID, SenderID: ownerID, IdempotencyKey: key, ProtocolVersion: MLSProtocolV1, Ciphertext: ciphertext}, targetID)
	if err == nil {
		s.announceRemoval(ctx, conversationID, ownerID)
	}
	return message, err
}

// announceRemoval wakes the remaining members and reports the activity
// after a committed removal.
func (s *Service) announceRemoval(ctx context.Context, conversationID, ownerID int64) {
	s.notifyConversationRecipients(ctx, conversationID, ownerID)
	s.publishActivity(ctx, ActivityMemberRemoved)
}

func (s *Service) CreateConversation(ctx context.Context, creatorID int64, kind ConversationKind, name string, participants []int64) (Conversation, error) {
	if err := checkConversationShape(kind, participants); err != nil {
		return Conversation{}, err
	}
	name, err := conversationName(kind, name)
	if err != nil {
		return Conversation{}, err
	}
	memberIDs, err := conversationMembers(creatorID, participants)
	if err != nil {
		return Conversation{}, err
	}
	return s.conversations.CreateConversation(ctx, Conversation{Kind: kind, Name: name, CreatedBy: creatorID}, memberIDs)
}

// checkConversationShape checks the kind and the number of other agents.
func checkConversationShape(kind ConversationKind, participants []int64) error {
	if kind != DirectConversation && kind != RoomConversation {
		return fmt.Errorf("%w: conversation kind must be direct or room", ErrInvalid)
	}
	if kind == DirectConversation && len(participants) != 1 {
		return fmt.Errorf("%w: a direct conversation needs one other agent", ErrInvalid)
	}
	if kind == RoomConversation && (len(participants) < 1 || len(participants) > 99) {
		return fmt.Errorf("%w: a room needs 2 to 100 agents", ErrInvalid)
	}
	return nil
}

// conversationName returns a room's trimmed name, or "" for a direct
// conversation.
func conversationName(kind ConversationKind, name string) (string, error) {
	if kind == DirectConversation {
		return "", nil
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 120 {
		return "", fmt.Errorf("%w: room name must be 1 to 120 characters", ErrInvalid)
	}
	return name, nil
}

// conversationMembers returns the creator and the participants, each
// positive and listed once.
func conversationMembers(creatorID int64, participants []int64) ([]int64, error) {
	memberSet := map[int64]struct{}{creatorID: {}}
	for _, id := range participants {
		if id <= 0 {
			return nil, fmt.Errorf("%w: agent IDs must be positive", ErrInvalid)
		}
		if _, exists := memberSet[id]; exists {
			return nil, fmt.Errorf("%w: conversation participants must be unique", ErrInvalid)
		}
		memberSet[id] = struct{}{}
	}
	memberIDs := make([]int64, 0, len(memberSet))
	for id := range memberSet {
		memberIDs = append(memberIDs, id)
	}
	return memberIDs, nil
}

func (s *Service) Conversations(ctx context.Context, agentID int64) ([]Conversation, error) {
	return s.conversations.ListForAgent(ctx, agentID)
}
