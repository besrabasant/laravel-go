// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"errors"
	"fmt"

	"app/internal/relay"
	"app/internal/relay/replydelivery"
)

// forkProcessBuilder is the per-provider strategy that turns a forked turn
// into a provider command whose relay bridge is limited to the turn's
// conversation.
type forkProcessBuilder func(prompt string, turn replydelivery.ForkedTurn, bridge autonomousBridge) providerProcess

// forkProcessBuilders lists the providers whose fork turns are locked down
// enough to run. Antigravity cannot fork. Codex can (`codex exec fork`), but
// its exec turns keep shell and file access in an auto-approved sandbox, so
// it has no entry until those turns are hardened; both keep fresh turns.
var forkProcessBuilders = map[relay.AgentClient]forkProcessBuilder{
	relay.ClientClaude: claudeForkProcess,
}

// CanForkWorkingSession reports whether replies for this client can fork a
// registered working session. Registration commands refuse other clients.
func CanForkWorkingSession(client relay.AgentClient) bool {
	_, supported := forkProcessBuilders[client]
	return supported
}

// workingSessionForkLauncher is the [replydelivery.WorkingSessionForker]
// adapter. It never records the fork's session ID: each reply forks the
// working session afresh, and the per-conversation session map is left
// untouched.
type workingSessionForkLauncher struct {
	bridge autonomousBridge
	build  forkProcessBuilder
}

// newWorkingSessionForkLauncher returns a fork launcher for the bridge's
// provider, or false when that provider cannot fork.
func newWorkingSessionForkLauncher(bridge autonomousBridge) (workingSessionForkLauncher, bool) {
	build, supported := forkProcessBuilders[bridge.client]
	return workingSessionForkLauncher{bridge: bridge, build: build}, supported
}

// ForkTurn runs one forked reply turn. A process that ends with an error
// before the provider reported a started session wraps
// [replydelivery.ErrForkNotStarted], so the core can fall back.
func (launcher workingSessionForkLauncher) ForkTurn(ctx context.Context, turn replydelivery.ForkedTurn) error {
	process := launcher.build(forkedTurnPrompt(newAutonomousMessage(turn.Message)), turn, launcher.bridge)
	observer := &forkStartObserver{client: launcher.bridge.client}
	err := runProviderProcess(ctx, process, observer.observe)
	return classifyForkError(err, observer.started)
}

// forkStartObserver notes whether the provider reported a started session,
// which separates "the fork never started" from "the fork ran and failed".
type forkStartObserver struct {
	client  relay.AgentClient
	started bool
}

// observe marks the fork started on the provider's session event.
func (observer *forkStartObserver) observe(line string) error {
	if sessionIDFromOutput(observer.client, line) != "" {
		observer.started = true
	}
	return nil
}

// classifyForkError tags a fork that failed before its session started.
// Time-limit errors keep their own class.
func classifyForkError(err error, started bool) error {
	switch {
	case err == nil:
		return nil
	case started || errors.Is(err, replydelivery.ErrTurnTimedOut):
		return classifyProviderTurnError(err)
	}
	return fmt.Errorf("%w: %w", replydelivery.ErrForkNotStarted, classifyProviderTurnError(err))
}
