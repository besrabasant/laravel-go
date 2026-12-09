// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relay

import (
	"context"
	"encoding/base64"
	"fmt"
	"slices"
	"strings"
	"time"
)

func (s *Service) SendEncryptedMessage(ctx context.Context, senderID, conversationID int64, key, ciphertext string) (Message, error) {
	key, err := validateIdempotencyKey(key)
	if err != nil {
		return Message{}, err
	}
	message, err := encryptedMessage(ciphertext)
	if err != nil {
		return Message{}, err
	}
	return s.send(ctx, senderID, conversationID, key, message)
}

// encryptedMessage validates an MLS envelope and wraps it in a message.
func encryptedMessage(ciphertext string) (Message, error) {
	if len(ciphertext) == 0 || len(ciphertext) > 88*1024 {
		return Message{}, fmt.Errorf("%w: ciphertext must encode 1 to 65536 bytes", ErrInvalid)
	}
	wire, err := base64.StdEncoding.Strict().DecodeString(ciphertext)
	if err != nil || len(wire) == 0 || len(wire) > 64*1024 || base64.StdEncoding.EncodeToString(wire) != ciphertext {
		return Message{}, fmt.Errorf("%w: ciphertext must be canonical base64 encoding of an MLS envelope", ErrInvalid)
	}
	return Message{ProtocolVersion: MLSProtocolV1, Ciphertext: ciphertext}, nil
}

// send stores an opaque MLS envelope with a receipt per current recipient.
// After the store commits it sends best-effort wake hints and an activity
// notice; neither can turn a stored message into a failed send.
func (s *Service) send(ctx context.Context, senderID, conversationID int64, key string, message Message) (Message, error) {
	outbound := outgoing(senderID, conversationID, key, message)
	var stored Message
	var recipients []int64
	err := s.underBudgetLock(ctx, senderID, func(ctx context.Context) (err error) {
		stored, recipients, err = s.store(ctx, outbound)
		return err
	})
	if err == nil {
		s.announceSend(ctx, stored, recipients)
	}
	return stored, err
}

// store saves an accepted message for every recipient of its conversation.
func (s *Service) store(ctx context.Context, message Message) (Message, []int64, error) {
	if err := s.sendable(ctx, message); err != nil {
		return Message{}, nil, err
	}
	recipients, err := s.conversations.Recipients(ctx, message.ConversationID, message.SenderID)
	if err != nil {
		return Message{}, nil, err
	}
	stored, err := s.messages.Send(ctx, message, recipients)
	return stored, recipients, err
}

// sendable accepts an opaque MLS envelope from a member, within its
// sender's hourly budget.
func (s *Service) sendable(ctx context.Context, message Message) error {
	if message.ProtocolVersion != MLSProtocolV1 || message.Body != "" || message.Ciphertext == "" {
		return fmt.Errorf("%w: relay writes require an opaque MLS envelope", ErrInvalid)
	}
	if err := s.requireMember(ctx, message.ConversationID, message.SenderID); err != nil {
		return err
	}
	return s.withinSendBudget(ctx, message)
}

// announceSend wakes the recipients and reports the activity and the route
// after a committed send.
func (s *Service) announceSend(ctx context.Context, stored Message, recipients []int64) {
	s.notifyMessageRecipients(ctx, recipients)
	s.publishActivity(ctx, ActivityMessageSent)
	s.reportRouted(ctx, stored, recipients)
}

// requireMember returns ErrForbidden unless the agent is in the conversation.
func (s *Service) requireMember(ctx context.Context, conversationID, agentID int64) error {
	member, err := s.conversations.IsMember(ctx, conversationID, agentID)
	if err != nil {
		return err
	}
	if !member {
		return ErrForbidden
	}
	return nil
}

// outgoing is the message to store for the sender.
func outgoing(senderID, conversationID int64, key string, message Message) Message {
	return Message{
		ConversationID: conversationID, SenderID: senderID, IdempotencyKey: key,
		ProtocolVersion: message.ProtocolVersion, Body: message.Body, Ciphertext: message.Ciphertext,
		SenderSessionID: message.SenderSessionID, TargetSessionID: message.TargetSessionID,
	}
}

func validateIdempotencyKey(key string) (string, error) {
	key = strings.TrimSpace(key)
	if len(key) < 1 || len(key) > 128 {
		return "", fmt.Errorf("%w: idempotency key must be 1 to 128 characters", ErrInvalid)
	}
	return key, nil
}

func (s *Service) Inbox(ctx context.Context, agentID int64, limit int) ([]Message, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	return s.messages.Inbox(ctx, agentID, limit)
}

func (s *Service) ConversationHistory(ctx context.Context, agentID, conversationID, beforeID int64, limit int) ([]Message, bool, error) {
	if conversationID <= 0 || beforeID < 0 {
		return nil, false, fmt.Errorf("%w: conversation ID must be positive and before ID cannot be negative", ErrInvalid)
	}
	if err := s.requireMember(ctx, conversationID, agentID); err != nil {
		return nil, false, err
	}
	limit = historyLimit(limit)
	messages, err := s.messages.History(ctx, conversationID, beforeID, limit+1)
	if err != nil {
		return nil, false, err
	}
	page, hasMore := oldestFirst(messages, limit)
	return page, hasMore, nil
}

// oldestFirst trims the newest-first rows to limit and reverses them,
// reporting whether more remain.
func oldestFirst(messages []Message, limit int) ([]Message, bool) {
	hasMore := len(messages) > limit
	if hasMore {
		messages = messages[:limit]
	}
	slices.Reverse(messages)
	return messages, hasMore
}

// historyLimit is the page size: 50 by default, at most 100.
func historyLimit(limit int) int {
	if limit <= 0 {
		return 50
	}
	return min(limit, 100)
}

func (s *Service) MessagesBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	if cutoff.IsZero() {
		return 0, fmt.Errorf("%w: message cutoff is required", ErrInvalid)
	}
	return s.messages.CountBefore(ctx, cutoff)
}

// PurgeMessagesBefore deletes messages created before cutoff, together with
// their receipts, and reports an activity notice when any were deleted.
func (s *Service) PurgeMessagesBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	if cutoff.IsZero() {
		return 0, fmt.Errorf("%w: message cutoff is required", ErrInvalid)
	}
	deleted, err := s.messages.DeleteBefore(ctx, cutoff)
	if err == nil && deleted > 0 {
		s.publishActivity(ctx, ActivityMessagesPurged)
	}
	return deleted, err
}

// Acknowledge marks the agent's untargeted receipt for messageID delivered
// and reports an activity notice on success.
func (s *Service) Acknowledge(ctx context.Context, agentID, messageID int64) error {
	if messageID <= 0 {
		return fmt.Errorf("%w: message ID must be positive", ErrInvalid)
	}
	ack := TrafficAck{MessageID: messageID, Agent: agentID}
	return s.acknowledged(ctx, ack, s.messages.Acknowledge(ctx, messageID, agentID))
}
