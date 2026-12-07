// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"os"
	"path/filepath"

	"app/internal/relay/livesession"
)

// codexThreadSnapshots reads the daemon's loaded threads and the candidates
// for a directory. Adapter: livesession.CodexThreadFinder.
type codexThreadSnapshots interface {
	Snapshot(ctx context.Context, socketPath, directory string) (livesession.CodexThreadSnapshot, error)
}

// codexServedThread is the Codex [liveTargetLocator]. Codex passes its MCP
// servers no thread ID but starts them in the thread's working directory,
// so the bridge picks a thread in its own directory with
// [codexThreadSelection], and nothing when that is ambiguous. It keeps state
// across attempts, so it is used through a pointer by one registration.
type codexServedThread struct {
	finder     codexThreadSnapshots
	socketPath string
	directory  string
	selection  codexThreadSelection
}

// LocateOwnSession reads the daemon once and returns the thread and socket
// once the selection settles.
func (locator *codexServedThread) LocateOwnSession(ctx context.Context) (LiveSessionRegistration, error) {
	snapshot, err := locator.finder.Snapshot(ctx, locator.socketPath, locator.directory)
	if err != nil {
		return LiveSessionRegistration{}, err
	}
	thread, err := locator.selection.observe(snapshot)
	target := livesession.CodexTarget{Thread: thread, SocketPath: locator.socketPath}
	return LiveSessionRegistration{Codex: target}, err
}

// codexWindowPresence is the Codex [liveSessionPresence]: the thread counts
// as open while exactly one Codex window in the bridge's directory, which
// is the thread's directory, is connected to the registered daemon. The
// daemon keeps the thread loaded after its window closes, so the bridge
// outlives the window.
type codexWindowPresence struct {
	attendance livesession.CodexAttendance
	socket     livesession.SocketResolver
	directory  string
}

// Present resolves the registered daemon socket and counts the windows.
func (presence codexWindowPresence) Present(own LiveSessionRegistration) (bool, error) {
	daemon, err := presence.socket.Resolve(own.Codex.SocketPath)
	if err != nil {
		return false, nil
	}
	windows, err := presence.attendance.Clients(daemon, presence.directory)
	return windows == 1, err
}

// codexControlSocketPath is the daemon's stable control-socket path:
// $CODEX_HOME/app-server-control/app-server-control.sock, with CODEX_HOME
// defaulting to ~/.codex.
func codexControlSocketPath() (string, error) {
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		userHome, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		home = filepath.Join(userHome, ".codex")
	}
	return filepath.Join(home, "app-server-control", "app-server-control.sock"), nil
}
