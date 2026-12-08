// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import (
	"context"
	"errors"
)

// MaxFullTurnsPerPeerPerHour bounds full background turns per sender, so a
// listed peer cannot keep the full agent busy.
const MaxFullTurnsPerPeerPerHour = 10

// ErrFullTurnNotStarted is wrapped by [FullAgentLauncher] adapters when the
// provider exited before it reported a session. The core then runs the
// relay-only turn in the same attempt ([FullFallbackNotStarted]).
var ErrFullTurnNotStarted = errors.New("full background turn did not start")

// FullTurn is one background turn run as the full agent.
type FullTurn struct {
	// Message is the relay message the turn answers.
	Message Message
	// Directory is the agent's working directory the turn runs in.
	Directory AgentWorkingDirectory
}

// FullAgentLauncher runs one full background turn: the provider runs in the
// agent's working directory with its normal tools and project instructions,
// but its relay server is a bridge scoped to the message's conversation and
// sender. It follows the [ReplyTurnLauncher] error contract and additionally
// wraps [ErrFullTurnNotStarted]. Adapter: one strategy per provider CLI.
type FullAgentLauncher interface {
	LaunchFullTurn(ctx context.Context, turn FullTurn) error
}
