// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"context"
	"fmt"
	"path/filepath"
	"time"
)

// codexFindTimeout bounds one discovery exchange with the daemon.
const codexFindTimeout = 15 * time.Second

// CodexThreadSnapshot is one read of the daemon for discovery: every loaded
// thread, and those that could be the one a bridge serves.
type CodexThreadSnapshot struct {
	// Loaded are all threads the daemon has loaded.
	Loaded []CodexThreadID
	// Matches are the loaded, persistent, top-level threads that take direct
	// input and run in the bridge's directory.
	Matches []CodexThreadID
}

// CodexThreadFinder reads the daemon for the thread a bridge serves. Codex
// starts a thread's MCP servers in the thread's working directory and passes
// them no thread ID, so candidates are matched by directory, using only read
// methods (thread/loaded/list and thread/read). Choosing among candidates
// over time is the caller's job.
type CodexThreadFinder struct {
	dialer AppServerDialer
	socket SocketResolver
}

// NewCodexThreadFinder reads the daemon through dialer after socket
// resolves its path to an owner-only socket.
func NewCodexThreadFinder(dialer AppServerDialer, socket SocketResolver) CodexThreadFinder {
	return CodexThreadFinder{dialer: dialer, socket: socket}
}

// Snapshot reads the loaded threads and the candidates for directory.
func (finder CodexThreadFinder) Snapshot(ctx context.Context, socketPath, directory string) (CodexThreadSnapshot, error) {
	socket, err := finder.socket.Resolve(socketPath)
	if err != nil {
		return CodexThreadSnapshot{}, fmt.Errorf("Codex app-server socket: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, codexFindTimeout)
	defer cancel()
	conn, err := finder.dialer.Dial(ctx, socket)
	if err != nil {
		return CodexThreadSnapshot{}, fmt.Errorf("connect to the Codex app-server: %w", err)
	}
	defer conn.Close()
	if err := initializeAppServer(ctx, conn); err != nil {
		return CodexThreadSnapshot{}, err
	}
	return readSnapshot(ctx, conn, filepath.Clean(directory))
}

// readSnapshot lists the loaded threads and reads each one.
func readSnapshot(ctx context.Context, conn AppServerConnection, directory string) (CodexThreadSnapshot, error) {
	loaded, err := listLoadedCodexThreads(ctx, conn)
	snapshot := CodexThreadSnapshot{Loaded: loaded}
	for _, id := range loaded {
		if summary, err := readCodexThread(ctx, conn, id); err == nil && servesDirectory(summary, directory) {
			snapshot.Matches = append(snapshot.Matches, id)
		}
	}
	return snapshot, err
}

// servesDirectory keeps a persistent top-level thread that takes direct
// input and runs in directory; sub-agent and ephemeral threads never
// receive pushes.
func servesDirectory(thread codexThreadSummary, directory string) bool {
	return thread.ParentThreadID == nil && !thread.Ephemeral && thread.acceptsDirectInput() && filepath.Clean(thread.Cwd) == directory
}
