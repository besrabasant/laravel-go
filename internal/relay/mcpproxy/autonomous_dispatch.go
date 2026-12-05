// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay"
)

// errAutonomousMessageUnacknowledged distinguishes a safe refusal from a failed tool call.
var errAutonomousMessageUnacknowledged = errors.New("provider left the relay message pending")

// verifyAutonomousAcknowledgement confirms the provider processed the notified item.
func verifyAutonomousAcknowledgement(ctx context.Context, session *mcp.ClientSession, messageID int64) error {
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "read_inbox", Arguments: map[string]any{}})
	if err != nil {
		return fmt.Errorf("verify autonomous message acknowledgement: %w", err)
	}
	if result == nil || result.IsError {
		return errors.New("secure inbox failed while verifying acknowledgement")
	}
	return requireAutonomousAcknowledgement(autonomousMessages(result), messageID)
}

// requireAutonomousAcknowledgement rejects a provider turn that leaves its message pending.
func requireAutonomousAcknowledgement(messages []autonomousMessage, messageID int64) error {
	for _, message := range messages {
		if message.ID == messageID {
			return fmt.Errorf("%w: %d", errAutonomousMessageUnacknowledged, messageID)
		}
	}
	return nil
}

// processAutonomousMessage retries provider failures and parks unacknowledged turns.
func processAutonomousMessage(ctx context.Context, session *mcp.ClientSession, client relay.AgentClient, message autonomousMessage, statePath string, seen map[int64]time.Time) error {
	seen[message.ID] = time.Now().Add(time.Minute)
	if err := saveAutonomousState(statePath, seen); err != nil {
		return err
	}
	if err := wakeAgentRuntime(ctx, client, message); err != nil {
		return errors.Join(err, saveAutonomousState(statePath, seen))
	}
	return completeAutonomousTurn(ctx, session, message, statePath, seen)
}

// completeAutonomousTurn verifies acknowledgement and backs off a turn left pending.
func completeAutonomousTurn(ctx context.Context, session *mcp.ClientSession, message autonomousMessage, statePath string, seen map[int64]time.Time) error {
	if err := verifyAutonomousAcknowledgement(ctx, session, message.ID); err != nil {
		return parkAutonomousTurn(message.ID, statePath, seen, err)
	}
	seen[message.ID] = time.Now().Add(30 * time.Minute)
	return saveAutonomousState(statePath, seen)
}

// parkAutonomousTurn delays unsafe unacknowledged messages while retrying transient errors sooner.
func parkAutonomousTurn(messageID int64, statePath string, seen map[int64]time.Time, cause error) error {
	if errors.Is(cause, errAutonomousMessageUnacknowledged) {
		seen[messageID] = time.Now().Add(24 * time.Hour)
	}
	return errors.Join(cause, saveAutonomousState(statePath, seen))
}
