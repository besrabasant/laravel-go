// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"errors"
	"log/slog"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// autonomousWorkerStarter starts one watcher attempt and reports whether it owns the local lease.
type autonomousWorkerStarter func(context.Context, *mcp.Server, autonomousBridge) (<-chan error, bool, error)

// autonomousRetryWaiter waits between watcher attempts without delaying bridge shutdown.
type autonomousRetryWaiter func(context.Context)

// autonomousInboxPoll performs one secure inbox read and reports transport or decoding failure.
type autonomousInboxPoll func(context.Context) error

// superviseAutonomousInbox restarts polling after worker failures while the bridge remains connected.
func superviseAutonomousInbox(ctx context.Context, server *mcp.Server, bridge autonomousBridge) {
	superviseAutonomousInboxWith(ctx, server, bridge, startAutonomousInbox, waitForAutonomousPoll)
}

// superviseAutonomousInboxWith retries worker startup and exit using injectable lifecycle boundaries.
func superviseAutonomousInboxWith(ctx context.Context, server *mcp.Server, bridge autonomousBridge, start autonomousWorkerStarter, wait autonomousRetryWaiter) {
	for ctx.Err() == nil {
		done, started, err := start(ctx, server, bridge)
		if err != nil {
			slog.Warn("start autonomous relay inbox", "error", err)
		} else if started {
			logAutonomousWorkerExit(waitForAutonomousWorker(ctx, done))
		}
		wait(ctx)
	}
}

// waitForAutonomousWorker waits for shutdown or reports an unexpected worker exit.
func waitForAutonomousWorker(ctx context.Context, done <-chan error) error {
	select {
	case <-ctx.Done():
		return nil
	case err := <-done:
		return canceledWorkerExit(ctx, err)
	}
}

// canceledWorkerExit suppresses a worker error caused by normal bridge shutdown.
func canceledWorkerExit(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return nil
	}
	if err == nil {
		return errors.New("autonomous relay inbox worker exited unexpectedly")
	}
	return err
}

// logAutonomousWorkerExit reports worker failures without logging message contents.
func logAutonomousWorkerExit(err error) {
	if err != nil {
		slog.Warn("autonomous relay inbox worker stopped; restarting", "error", err)
	}
}
