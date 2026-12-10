// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// recoverInvitationsForInbox resumes pending invitations before an inbox
// read, as [recoverPendingInvitations] does, but under retries' backoff:
// only invitations that are due are attempted, and a failed one is logged
// and rescheduled instead of failing the read. The directory listing is
// fetched only when some invitation is due. Pending lifecycle messages are
// still delivered, and their failure still fails the read.
func recoverInvitationsForInbox(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, retries *invitationRetries) error {
	pending, err := crypto.PendingInvites(ctx)
	if err != nil {
		return fmt.Errorf("list pending local MLS invitations: %w", err)
	}
	if due := retries.due(pending, time.Now()); len(due) > 0 {
		retryDueInvitations(ctx, remote, crypto, retries, due)
	}
	return deliverPendingLifecycleMessages(ctx, remote, crypto)
}

// retryDueInvitations attempts each due invitation once and records the
// outcomes; a failed directory listing counts as a failure of each.
func retryDueInvitations(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, retries *invitationRetries, due []PendingInvitation) {
	names, err := relayAgentNames(ctx, remote)
	if err != nil {
		err = fmt.Errorf("read relay recipient identities for recovery: %w", err)
	}
	for _, invitation := range due {
		attempt := err
		if attempt == nil {
			attempt = recoverPendingInvitation(ctx, remote, crypto, names, invitation)
		}
		if attempt != nil {
			slog.Debug("retry a pending MLS invitation later", "conversation_id", invitation.ConversationID, "error", attempt)
		}
		retries.record(invitation, attempt, time.Now())
	}
}
