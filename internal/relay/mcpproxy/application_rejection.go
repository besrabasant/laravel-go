// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay"
)

// errApplicationSetAside marks a message the relay refused for good; it
// was set aside in the local outbox and will not be retried.
var errApplicationSetAside = errors.New("the relay refused this message for good; it was set aside and will not be retried")

// permanentRejections maps relay refusals that a retry cannot change (the
// conversation is gone, the sender is not a member, or the key was used
// for other content) to the reason recorded locally. A rate limit or a
// transport error is temporary and is not listed.
var permanentRejections = map[string]string{
	relay.ErrForbidden.Error(): "forbidden",
	relay.ErrNotFound.Error():  "not_found",
	relay.ErrConflict.Error():  "conflict",
}

// permanentRejection returns the reason when the relay refused the
// message for good, or "" when it was accepted or may be retried.
func permanentRejection(result *mcp.CallToolResult) string {
	if result == nil || !result.IsError {
		return ""
	}
	text := callResultText(result)
	for message, reason := range permanentRejections {
		if strings.Contains(text, message) {
			return reason
		}
	}
	return ""
}

// callResultText joins the text content of a tool result.
func callResultText(result *mcp.CallToolResult) string {
	var text strings.Builder
	for _, content := range result.Content {
		if item, ok := content.(*mcp.TextContent); ok {
			text.WriteString(item.Text)
		}
	}
	return text.String()
}

// setAsideApplicationMessage records the refusal locally so the message
// stops blocking later sends.
func setAsideApplicationMessage(ctx context.Context, crypto MLSClient, message ApplicationMessageDelivery, reason string) error {
	if err := crypto.RejectApplicationMessage(ctx, message.IdempotencyKey, reason); err != nil {
		return fmt.Errorf("set aside a message the relay refused: %w", err)
	}
	slog.Warn("set aside an encrypted message the relay refused", "conversation_id", message.ConversationID, "reason", reason)
	return fmt.Errorf("%w (%s)", errApplicationSetAside, reason)
}
