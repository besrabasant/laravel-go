// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"

	"app/internal/relay"
	"app/internal/relay/replydelivery"
)

// fullAgentLauncher is the [replydelivery.FullAgentLauncher] adapter: it
// runs the provider in the agent's working directory with the user's own
// configuration, replaces the relay server with a bridge scoped to the
// message's conversation and sender, and resumes one provider session per
// directory and conversation. The turn time limit and process-group cleanup
// of [runProviderProcess] apply.
type fullAgentLauncher struct {
	bridge           autonomousBridge
	strategy         fullTurnStrategy
	sessions         fullSessionStore
	scratchDirectory string // Owner-only watcher directory for per-turn files.
}

// LaunchFullTurn runs one full turn. A turn that could not be built, or that
// failed before the provider reported a session, wraps
// [replydelivery.ErrFullTurnNotStarted] and forgets a resumed session, which
// may be stale, so the next full turn starts a new one.
func (launcher fullAgentLauncher) LaunchFullTurn(ctx context.Context, turn replydelivery.FullTurn) error {
	request := launcher.request(turn)
	defer os.Remove(request.scratch)
	process, err := launcher.strategy.process(request)
	if err != nil {
		return fmt.Errorf("%w: %w", replydelivery.ErrFullTurnNotStarted, err)
	}
	observer := &fullSessionObserver{client: launcher.bridge.client, sessions: launcher.sessions, key: fullKeyFor(turn)}
	err = classifyFullTurnError(runProviderProcess(ctx, process, observer.observe), observer.started)
	if errors.Is(err, replydelivery.ErrFullTurnNotStarted) && request.sessionID != "" {
		_ = launcher.sessions.forget(observer.key)
	}
	return err
}

// request assembles the strategy input for turn.
func (launcher fullAgentLauncher) request(turn replydelivery.FullTurn) fullTurnRequest {
	conversation := strconv.FormatInt(int64(turn.Message.ConversationID), 10)
	return fullTurnRequest{
		prompt: fullTurnPrompt(newAutonomousMessage(turn.Message)), directory: string(turn.Directory),
		sessionID: launcher.sessions.lookup(fullKeyFor(turn)), relay: newScopedChildBridgeCommand(launcher.bridge, turn.Message),
		scratch: filepath.Join(launcher.scratchDirectory, launcher.bridge.installationID+".full-mcp-"+conversation+".json"),
	}
}

// fullKeyFor is the session key of a turn.
func fullKeyFor(turn replydelivery.FullTurn) fullSessionKey {
	return fullSessionKey{Directory: string(turn.Directory), ConversationID: int64(turn.Message.ConversationID)}
}

// fullSessionObserver records the session a full turn reports; seeing one
// also marks the turn as started.
type fullSessionObserver struct {
	client   relay.AgentClient
	sessions fullSessionStore
	key      fullSessionKey
	started  bool
}

// observe stores the first reported session ID of the turn.
func (observer *fullSessionObserver) observe(line string) error {
	sessionID := sessionIDFromOutput(observer.client, line)
	if sessionID == "" || observer.started {
		return nil
	}
	observer.started = true
	if err := observer.sessions.remember(observer.key, sessionID); err != nil {
		slog.Warn("record full-turn provider session", "error", err)
	}
	return nil
}

// classifyFullTurnError tags a turn that failed before its session started,
// and reports a clean run without a session like a fresh turn does.
func classifyFullTurnError(err error, started bool) error {
	switch {
	case err == nil && !started:
		return replydelivery.ErrSessionNotRecorded
	case err == nil:
		return nil
	case started || errors.Is(err, replydelivery.ErrTurnTimedOut):
		return classifyProviderTurnError(err)
	}
	return fmt.Errorf("%w: %w", replydelivery.ErrFullTurnNotStarted, classifyProviderTurnError(err))
}
