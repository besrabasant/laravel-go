// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestAutonomousSupervisorRestartsExitedWorker verifies that a dead worker is started again.
func TestAutonomousSupervisorRestartsExitedWorker(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	attempts := 0
	start := restartAfterWorkerError(cancel, &attempts)
	superviseAutonomousInboxWith(ctx, nil, autonomousBridge{}, start, waitWithoutDelay)
	assertSupervisorAttempts(t, attempts, 2)
}

// TestAutonomousSupervisorRetriesLeaseConflicts verifies lock contention does not disable polling.
func TestAutonomousSupervisorRetriesLeaseConflicts(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	attempts := 0
	start := retryLeaseConflict(cancel, &attempts)
	superviseAutonomousInboxWith(ctx, nil, autonomousBridge{}, start, waitWithoutDelay)
	assertSupervisorAttempts(t, attempts, 2)
}

// TestAutonomousSupervisorStopsAfterBridgeCancellation verifies shutdown does not restart polling.
func TestAutonomousSupervisorStopsAfterBridgeCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	assertSupervisorShutdown(t, ctx, cancel)
}

// restartAfterWorkerError simulates an exited worker followed by normal bridge cancellation.
func restartAfterWorkerError(cancel context.CancelFunc, attempts *int) autonomousWorkerStarter {
	return func(context.Context, *mcp.Server, autonomousBridge) (<-chan error, bool, error) {
		*attempts += 1
		if *attempts == 1 {
			return workerErrorChannel(errors.New("worker stopped")), true, nil
		}
		cancel()
		return nil, false, nil
	}
}

// retryLeaseConflict simulates an active same-installation watcher that later releases its lock.
func retryLeaseConflict(cancel context.CancelFunc, attempts *int) autonomousWorkerStarter {
	return func(context.Context, *mcp.Server, autonomousBridge) (<-chan error, bool, error) {
		*attempts += 1
		if *attempts == 2 {
			cancel()
		}
		return nil, false, nil
	}
}

// workerErrorChannel returns one buffered worker failure without creating a real MCP process.
func workerErrorChannel(err error) <-chan error {
	done := make(chan error, 1)
	done <- err
	return done
}

// assertSupervisorShutdown confirms the supervisor exits when its MCP bridge context is canceled.
func assertSupervisorShutdown(t *testing.T, ctx context.Context, cancel context.CancelFunc) {
	t.Helper()
	started := make(chan struct{}, 1)
	finished := startSupervisorForShutdown(ctx, cancel, started)
	waitForSupervisorStart(t, started)
	waitForSupervisorExit(t, cancel, finished)
}

// startSupervisorForShutdown starts a worker that remains active until the bridge closes.
func startSupervisorForShutdown(ctx context.Context, cancel context.CancelFunc, started chan<- struct{}) <-chan struct{} {
	finished := make(chan struct{})
	start := func(context.Context, *mcp.Server, autonomousBridge) (<-chan error, bool, error) {
		started <- struct{}{}
		return make(chan error), true, nil
	}
	go func() {
		superviseAutonomousInboxWith(ctx, nil, autonomousBridge{}, start, waitWithoutDelay)
		close(finished)
	}()
	return finished
}

// waitForSupervisorStart fails if the watcher supervisor does not begin promptly.
func waitForSupervisorStart(t *testing.T, started <-chan struct{}) {
	t.Helper()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("watcher supervisor did not start")
	}
}

// waitForSupervisorExit cancels the bridge and confirms the polling supervisor stops.
func waitForSupervisorExit(t *testing.T, cancel context.CancelFunc, finished <-chan struct{}) {
	t.Helper()
	cancel()
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("watcher supervisor continued after bridge cancellation")
	}
}

// waitWithoutDelay makes retry policy tests deterministic without real polling sleeps.
func waitWithoutDelay(context.Context) {}

// assertSupervisorAttempts checks the exact number of worker start attempts.
func assertSupervisorAttempts(t *testing.T, actual, expected int) {
	t.Helper()
	if actual != expected {
		t.Fatalf("worker start attempts = %d, want %d", actual, expected)
	}
}
