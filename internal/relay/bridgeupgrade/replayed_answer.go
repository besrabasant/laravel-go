// SPDX-License-Identifier: MIT
// Version: 1.0.0

package bridgeupgrade

import (
	"log/slog"
	"sync/atomic"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
)

// replayedAnswer keeps the server's answer to a replayed opening request
// (initialize or server/discover) from the agent, which got its answer from an earlier image. The zero
// value swallows nothing.
type replayedAnswer struct {
	id      jsonrpc.ID
	waiting atomic.Bool
}

// expect makes the answer to id the one to swallow.
func (answer *replayedAnswer) expect(id jsonrpc.ID) {
	answer.id = id
	answer.waiting.Store(true)
}

// swallows reports whether message is that answer, at most once. A refused
// handshake is logged, since the agent will not see it.
func (answer *replayedAnswer) swallows(message jsonrpc.Message) bool {
	response, ok := message.(*jsonrpc.Response)
	if !ok || response.ID != answer.id || !answer.waiting.CompareAndSwap(true, false) {
		return false
	}
	if response.Error != nil {
		slog.Warn("the new bridge refused the agent's replayed MCP handshake", "error", response.Error)
	}
	return true
}
