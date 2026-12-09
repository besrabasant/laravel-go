// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"fmt"

	"app/internal/relay"
	"app/internal/relay/replydelivery"
)

// runAutonomousTurn resumes the persistent provider thread for one relay
// conversation and records the thread ID the provider reports.
func runAutonomousTurn(ctx context.Context, bridge autonomousBridge, message autonomousMessage, prompt, workspace string) error {
	sessionID := bridge.sessions[message.ConversationID]
	executable, arguments := autonomousCommand(bridge, prompt, workspace, sessionID)
	if executable == "" {
		return fmt.Errorf("no autonomous runtime for client %q", bridge.client)
	}
	return executeAutonomousCommand(ctx, providerProcess{executable: executable, arguments: arguments, directory: workspace}, bridge, message)
}

// autonomousCommand is the client runtime's CLI command, or "" for a
// client without one.
func autonomousCommand(bridge autonomousBridge, prompt, workspace, sessionID string) (string, []string) {
	runtime, ok := turnRuntimes[bridge.client]
	if !ok {
		return "", nil
	}
	return runtime.Command(bridge, prompt, workspace, sessionID)
}

// executeAutonomousCommand runs a per-conversation turn and persists the
// first provider thread ID it reports; transcript output is never kept.
func executeAutonomousCommand(ctx context.Context, process providerProcess, bridge autonomousBridge, message autonomousMessage) error {
	record := func(line string) error {
		return persistFirstSessionID(bridge, message, sessionIDFromOutput(bridge.client, line))
	}
	return requireSavedAutonomousSession(bridge, message, runProviderProcess(ctx, process, record))
}

// requireSavedAutonomousSession reports a successful turn that did not expose
// its thread ID with [replydelivery.ErrSessionNotRecorded], so delivery is
// judged by acknowledgement and the next turn starts a new thread.
func requireSavedAutonomousSession(bridge autonomousBridge, message autonomousMessage, runErr error) error {
	if runErr != nil || bridge.sessions[message.ConversationID] != "" {
		return runErr
	}
	return replydelivery.ErrSessionNotRecorded
}

// persistFirstSessionID records the conversation's first provider thread ID
// and ignores later ones.
func persistFirstSessionID(bridge autonomousBridge, message autonomousMessage, sessionID string) error {
	if bridge.sessions[message.ConversationID] != "" {
		return nil
	}
	return persistProviderSessionID(bridge, message, sessionID)
}

// sessionIDFromOutput extracts only the known provider thread identifier field.
func sessionIDFromOutput(client relay.AgentClient, line string) string {
	runtime, ok := turnRuntimes[client]
	if !ok {
		return ""
	}
	return runtime.SessionID(line)
}

// persistProviderSessionID stores a discovered provider thread beside retry state.
func persistProviderSessionID(bridge autonomousBridge, message autonomousMessage, sessionID string) error {
	if sessionID == "" || bridge.sessions[message.ConversationID] == sessionID {
		return nil
	}
	sessions := copyAutonomousSessions(bridge.sessions)
	sessions[message.ConversationID] = sessionID
	if err := saveAutonomousSessions(bridge.sessionPath, sessions); err != nil {
		return err
	}
	bridge.sessions[message.ConversationID] = sessionID
	return nil
}
