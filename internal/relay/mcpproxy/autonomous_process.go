// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"app/internal/relay"
)

// runAutonomousTurn resumes the persistent provider thread for one relay conversation.
func runAutonomousTurn(ctx context.Context, bridge autonomousBridge, message autonomousMessage, workspace, sessionID string) error {
	executable, arguments := autonomousCommand(bridge, message, workspace, sessionID)
	if executable == "" {
		return fmt.Errorf("no autonomous runtime for client %q", bridge.client)
	}
	return executeAutonomousCommand(ctx, executable, arguments, workspace, bridge, message)
}

// autonomousCommand selects the provider CLI and resumes its local relay transcript.
func autonomousCommand(bridge autonomousBridge, message autonomousMessage, workspace, sessionID string) (string, []string) {
	prompt := autonomousPrompt(message)
	switch bridge.client {
	case relay.ClientCodex:
		return "codex", codexAutonomousArguments(prompt, workspace, bridge, sessionID)
	case relay.ClientClaude:
		return "claude", claudeAutonomousArguments(prompt, sessionID)
	case relay.ClientAntigravity:
		return "agy", antigravityAutonomousArguments(prompt, sessionID)
	default:
		return "", nil
	}
}

// executeAutonomousCommand captures only provider session IDs and discards transcript output.
func executeAutonomousCommand(ctx context.Context, executable string, arguments []string, workspace string, bridge autonomousBridge, message autonomousMessage) error {
	runtimeContext, cancel := context.WithTimeout(ctx, autonomousRuntimeTimeout)
	defer cancel()
	command := exec.CommandContext(runtimeContext, executable, arguments...)
	command.Dir, command.Env = workspace, append(os.Environ(), "AGENT_RELAY_AUTONOMOUS_CHILD=1")
	command.Stderr = io.Discard
	return runAutonomousProviderCommand(command, bridge, message)
}

// runAutonomousProviderCommand streams output through the session ID parser without logging it.
func runAutonomousProviderCommand(command *exec.Cmd, bridge autonomousBridge, message autonomousMessage) error {
	stdout, err := command.StdoutPipe()
	if err != nil {
		return fmt.Errorf("capture autonomous session output: %w", err)
	}
	if err = command.Start(); err != nil {
		return fmt.Errorf("start autonomous provider turn: %w", err)
	}
	readErr, waitErr := captureAndWaitAutonomousCommand(stdout, command, bridge, message)
	return requireSavedAutonomousSession(bridge, message, errors.Join(readErr, waitErr))
}

// requireSavedAutonomousSession rejects a successful turn that did not expose its thread ID.
func requireSavedAutonomousSession(bridge autonomousBridge, message autonomousMessage, runErr error) error {
	if runErr != nil || bridge.sessions[message.ConversationID] != "" {
		return runErr
	}
	return errors.New("provider turn did not return a persistent session ID")
}

// captureAndWaitAutonomousCommand drains output before waiting for process completion.
func captureAndWaitAutonomousCommand(stdout io.Reader, command *exec.Cmd, bridge autonomousBridge, message autonomousMessage) (error, error) {
	readErr := captureAutonomousSessionID(stdout, bridge, message)
	return readErr, command.Wait()
}

// captureAutonomousSessionID persists provider thread IDs and never retains model output.
func captureAutonomousSessionID(output io.Reader, bridge autonomousBridge, message autonomousMessage) error {
	scanner := bufio.NewScanner(output)
	scanner.Buffer(make([]byte, 4096), 32*1024*1024)
	var persistErr error
	for scanner.Scan() {
		persistErr = persistFirstSessionID(persistErr, bridge, message, scanner.Text())
	}
	return errors.Join(persistErr, scanner.Err())
}

// persistFirstSessionID records the first provider session ID while output continues draining.
func persistFirstSessionID(previous error, bridge autonomousBridge, message autonomousMessage, line string) error {
	if previous != nil || bridge.sessions[message.ConversationID] != "" {
		return previous
	}
	return persistProviderSessionID(bridge, message, sessionIDFromOutput(bridge.client, line))
}

// sessionIDFromOutput extracts only the known provider thread identifier field.
func sessionIDFromOutput(client relay.AgentClient, line string) string {
	switch client {
	case relay.ClientCodex:
		return codexSessionID(line)
	case relay.ClientAntigravity:
		return antigravitySessionID(line)
	case relay.ClientClaude:
		return claudeSessionID(line)
	default:
		return ""
	}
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

// normalizeProviderOutput removes an optional JSON line prefix before decoding provider events.
func normalizeProviderOutput(line string) string {
	return strings.TrimSpace(strings.TrimPrefix(line, "data: "))
}
