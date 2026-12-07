// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build unix

package mcpproxy

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
)

// keepAwakeOnTerminalStop catches the terminal stop signal (Ctrl+Z) so a
// suspended agent window does not freeze its bridge. A frozen bridge keeps
// the per-installation watcher lock while it can run no reply turns, which
// leaves every message to that agent waiting. Reply turns run in their own
// process group, so they do not need the suspended window. A caught signal
// is reset to its default for child processes, so providers keep normal job
// control. SIGSTOP cannot be caught and still freezes the bridge.
func keepAwakeOnTerminalStop(ctx context.Context) {
	stops := make(chan os.Signal, 1)
	signal.Notify(stops, syscall.SIGTSTP)
	go ignoreTerminalStops(ctx, stops)
}

// ignoreTerminalStops drains caught stop signals until the bridge closes.
func ignoreTerminalStops(ctx context.Context, stops chan os.Signal) {
	defer signal.Stop(stops)
	for {
		select {
		case <-ctx.Done():
			return
		case <-stops:
			slog.Info("agent window suspended; relay bridge keeps answering in the background")
		}
	}
}
