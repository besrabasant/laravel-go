// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"context"
	"fmt"
	"slices"
)

// codexThreadSummary is the part of a thread/read reply the relay uses:
// identity, working directory, and whether the daemon takes direct turn
// input for the thread. Message text (preview, name, turns) is not decoded.
//
// Example: {"id":"019a...","cwd":"/home/me/project","canAcceptDirectInput":true,"parentThreadId":null,"ephemeral":false}
type codexThreadSummary struct {
	ID                   CodexThreadID `json:"id"`
	Cwd                  string        `json:"cwd"`
	CanAcceptDirectInput *bool         `json:"canAcceptDirectInput"`
	ParentThreadID       *string       `json:"parentThreadId"`
	Ephemeral            bool          `json:"ephemeral"`
}

// acceptsDirectInput reports whether the daemon said it takes turn input
// for this loaded thread; unknown counts as no.
func (thread codexThreadSummary) acceptsDirectInput() bool {
	return thread.CanAcceptDirectInput != nil && *thread.CanAcceptDirectInput
}

// codexThreadReadParams asks for thread metadata only, never its turns.
type codexThreadReadParams struct {
	ThreadID     string `json:"threadId"`
	IncludeTurns bool   `json:"includeTurns"`
}

// readCodexThread runs the read-only thread/read for one thread.
func readCodexThread(ctx context.Context, conn AppServerConnection, thread CodexThreadID) (codexThreadSummary, error) {
	var reply struct {
		Thread codexThreadSummary `json:"thread"`
	}
	if err := conn.Call(ctx, "thread/read", codexThreadReadParams{ThreadID: string(thread)}, &reply); err != nil {
		return codexThreadSummary{}, fmt.Errorf("read Codex thread: %w", err)
	}
	return reply.Thread, nil
}

// codexLoadedThreads is the thread/loaded/list reply.
type codexLoadedThreads struct {
	Data []CodexThreadID `json:"data"`
}

// listLoadedCodexThreads returns the threads the daemon has in memory.
func listLoadedCodexThreads(ctx context.Context, conn AppServerConnection) ([]CodexThreadID, error) {
	var loaded codexLoadedThreads
	if err := conn.Call(ctx, "thread/loaded/list", struct{}{}, &loaded); err != nil {
		return nil, fmt.Errorf("list open Codex threads: %w", err)
	}
	return loaded.Data, nil
}

// codexThreadLoaded reports whether thread is among the loaded threads.
func codexThreadLoaded(ctx context.Context, conn AppServerConnection, thread CodexThreadID) (bool, error) {
	loaded, err := listLoadedCodexThreads(ctx, conn)
	return slices.Contains(loaded, thread), err
}
