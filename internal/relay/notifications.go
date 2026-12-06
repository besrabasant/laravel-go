// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relay

import (
	"context"
	"log/slog"
)

// MessageNotifier delivers a best-effort wake hint after an inbox record is durable. */
type MessageNotifier interface {
	NotifyAgent(context.Context, int64) error
}

// notifyMessageRecipients wakes recipients without changing durable send success. */
func (s *Service) notifyMessageRecipients(ctx context.Context, recipients []int64) {
	if s.notifier == nil {
		return
	}
	for _, recipientID := range recipients {
		if err := s.notifier.NotifyAgent(ctx, recipientID); err != nil {
			slog.WarnContext(ctx, "relay inbox wake notification failed", "agent_id", recipientID, "error", err)
		}
	}
}

// notifyConversationRecipients resolves current recipients before dispatching a wake hint. */
func (s *Service) notifyConversationRecipients(ctx context.Context, conversationID, senderID int64) {
	recipients, err := s.conversations.Recipients(ctx, conversationID, senderID)
	if err != nil {
		slog.WarnContext(ctx, "resolve relay wake recipients", "error", err)
		return
	}
	s.notifyMessageRecipients(ctx, recipients)
}
