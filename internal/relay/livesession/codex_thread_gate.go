// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"

	"app/internal/relay/replydelivery"
)

// codexThreadGate decides, with read-only daemon calls and the attendance
// check, whether a push may reach a thread: it must be loaded, take direct
// input, be the only top-level thread in its directory, and have exactly
// one Codex window in that directory connected to this daemon. Anything
// else is unavailable: the daemon keeps a closed window's thread loaded and
// would run a pushed turn headless.
type codexThreadGate struct {
	thread     CodexThreadID
	daemon     string
	attendance CodexAttendance
	// unprotectedAllowed admits a thread without approvals because the
	// user allow-listed the message's sender for such threads.
	unprotectedAllowed bool
}

// requireOpen runs the checks; nothing is sent to the thread.
func (gate codexThreadGate) requireOpen(ctx context.Context, conn AppServerConnection) error {
	loaded, err := listLoadedCodexThreads(ctx, conn)
	if err != nil {
		return fmt.Errorf("%w: %w", replydelivery.ErrLiveOfferNotSent, err)
	}
	if !slices.Contains(loaded, gate.thread) {
		return fmt.Errorf("%w: Codex thread is not open", replydelivery.ErrLiveSessionUnavailable)
	}
	summary, err := readCodexThread(ctx, conn, gate.thread)
	if err != nil || !summary.acceptsDirectInput() {
		return fmt.Errorf("%w: Codex thread does not take direct input", replydelivery.ErrLiveSessionUnavailable)
	}
	if countThreadsIn(ctx, conn, loaded, filepath.Clean(summary.Cwd)) != 1 {
		return fmt.Errorf("%w: several Codex threads share the thread's directory", replydelivery.ErrLiveSessionUnavailable)
	}
	return gate.requireOneWindow(summary.Cwd)
}

// requireOneWindow wants exactly one Codex window in directory connected to
// this daemon; with two, the push could appear in the other window's thread.
func (gate codexThreadGate) requireOneWindow(directory string) error {
	windows, err := gate.attendance.Clients(gate.daemon, directory)
	switch {
	case err != nil || windows == 0:
		return fmt.Errorf("%w: no Codex window has the thread open", replydelivery.ErrLiveSessionUnavailable)
	case windows > 1:
		return fmt.Errorf("%w: several Codex windows share the thread's directory", replydelivery.ErrLiveSessionUnavailable)
	}
	return nil
}

// countThreadsIn counts loaded, persistent, top-level threads that run in
// directory; a thread that cannot be read counts, so it fails closed.
func countThreadsIn(ctx context.Context, conn AppServerConnection, loaded []CodexThreadID, directory string) int {
	count := 0
	for _, id := range loaded {
		summary, err := readCodexThread(ctx, conn, id)
		if err != nil || summary.ParentThreadID == nil && !summary.Ephemeral && filepath.Clean(summary.Cwd) == directory {
			count++
		}
	}
	return count
}
