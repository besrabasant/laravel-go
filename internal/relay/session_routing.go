// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relay

import (
	"context"
	"fmt"
	"slices"
)

// Route names the sending session and the one recipient session that may
// claim a message; zero values mean none (an agent-level message).
type Route struct {
	SenderSession int64
	TargetSession int64
}

// SendRoutedMessage sends like [Service.SendEncryptedMessage] with a route.
// The target must be a live session of a recipient of the conversation.
func (s *Service) SendRoutedMessage(ctx context.Context, senderID, conversationID int64, key, ciphertext string, route Route) (Message, error) {
	message, err := encryptedMessage(ciphertext)
	if err != nil {
		return Message{}, err
	}
	if err := s.checkTarget(ctx, senderID, conversationID, route.TargetSession); err != nil {
		return Message{}, err
	}
	message.SenderSessionID, message.TargetSessionID = optionalID(route.SenderSession), optionalID(route.TargetSession)
	key, err = validateIdempotencyKey(key)
	if err != nil {
		return Message{}, err
	}
	return s.send(ctx, senderID, conversationID, key, message)
}

// checkTarget accepts no target, or a live session of a recipient.
func (s *Service) checkTarget(ctx context.Context, senderID, conversationID, target int64) error {
	if target == 0 {
		return nil
	}
	credential, err := s.sessions.SessionCredential(ctx, target)
	if err != nil || credential.Revoked {
		return fmt.Errorf("%w: target session does not exist or was revoked", ErrInvalid)
	}
	recipients, err := s.conversations.Recipients(ctx, conversationID, senderID)
	if err != nil {
		return err
	}
	if !slices.Contains(recipients, credential.AgentID) {
		return fmt.Errorf("%w: target session belongs to no recipient of this conversation", ErrInvalid)
	}
	return nil
}

// SessionInbox returns the agent's untargeted messages and those targeted to
// sessionID; messages for the agent's other sessions are never listed.
func (s *Service) SessionInbox(ctx context.Context, agentID, sessionID int64, limit int) ([]Message, error) {
	return s.sessions.SessionInbox(ctx, agentID, sessionID, clampLimit(limit))
}

// AcknowledgeAsSession acknowledges an untargeted message or one targeted to
// sessionID; a message for another session is refused.
func (s *Service) AcknowledgeAsSession(ctx context.Context, agentID, sessionID, messageID int64) error {
	if messageID <= 0 {
		return fmt.Errorf("%w: message ID must be positive", ErrInvalid)
	}
	ack := TrafficAck{MessageID: messageID, Agent: agentID, Session: sessionID}
	return s.acknowledged(ctx, ack, s.sessions.AcknowledgeAsSession(ctx, messageID, agentID, sessionID))
}

// requireSharedConversation allows an agent itself or a conversation peer.
func (s *Service) requireSharedConversation(ctx context.Context, callerID, agentID int64) error {
	if callerID == agentID {
		return nil
	}
	conversations, err := s.conversations.ListForAgent(ctx, callerID)
	if err != nil {
		return err
	}
	for _, conversation := range conversations {
		if member, err := s.conversations.IsMember(ctx, conversation.ID, agentID); err != nil || member {
			return err
		}
	}
	return ErrForbidden
}

// optionalID maps 0 to nil.
func optionalID(id int64) *int64 {
	if id == 0 {
		return nil
	}
	return &id
}

// clampLimit applies the inbox page bounds.
func clampLimit(limit int) int {
	if limit <= 0 {
		return 50
	}
	return min(limit, 100)
}

// InboxIDs lists what [Service.SessionInbox] (sessionID > 0) or
// [Service.Inbox] (sessionID 0) would return, with only the routing fields:
// ID, conversation, sender, sender and target session and creation time.
// Pollers that only decide whether something new arrived use it, so no
// ciphertext leaves the database.
func (s *Service) InboxIDs(ctx context.Context, agentID, sessionID int64, limit int) ([]Message, error) {
	return s.sessions.InboxIDs(ctx, agentID, sessionID, clampLimit(limit))
}
