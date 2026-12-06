// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"errors"
	"testing"
)

// TestAutonomousWorkerLockAllowsOnlyOnePoller protects a single local installation.
func TestAutonomousWorkerLockAllowsOnlyOnePoller(t *testing.T) {
	path := t.TempDir() + "/worker.lock"
	first, err := tryAutonomousLock(path)
	assertAutonomousLock(t, first, err)
	assertAutonomousLockUnavailable(t, path)
	assertAutonomousLockReopens(t, first, path)
}

// assertAutonomousLock checks the first exclusive lock acquisition.
func assertAutonomousLock(t *testing.T, lock interface{ Unlock() error }, err error) {
	t.Helper()
	if err != nil || lock == nil {
		t.Fatalf("first watcher lock = %v, %v", lock, err)
	}
}

// assertAutonomousLockUnavailable checks that a second worker cannot acquire the lock.
func assertAutonomousLockUnavailable(t *testing.T, path string) {
	t.Helper()
	lock, err := tryAutonomousLock(path)
	if err != nil || lock != nil {
		t.Fatalf("second watcher lock = %v, %v", lock, err)
	}
}

// assertAutonomousLockReopens checks that a lock can be reacquired after shutdown.
func assertAutonomousLockReopens(t *testing.T, first interface{ Unlock() error }, path string) {
	t.Helper()
	if err := first.Unlock(); err != nil {
		t.Fatal(err)
	}
	second, err := tryAutonomousLock(path)
	if err != nil || second == nil {
		t.Fatalf("reopened watcher lock = %v, %v", second, err)
	}
	_ = second.Unlock()
}

// TestAutonomousAckCheckRejectsUnprocessedMessages keeps denied turns pending.
func TestAutonomousAckCheckRejectsUnprocessedMessages(t *testing.T) {
	message := autonomousMessage{ID: 41, ConversationID: 9}
	if err := requireAutonomousAcknowledgement([]autonomousMessage{message}, message.ID); err == nil {
		t.Fatal("pending message was treated as acknowledged")
	}
	if err := requireAutonomousAcknowledgement(nil, message.ID); err != nil {
		t.Fatalf("acknowledged message was rejected: %v", err)
	}
}

// TestAutonomousInboxRestartsAfterRepeatedReadFailures bounds stale MCP sessions.
func TestAutonomousInboxRestartsAfterRepeatedReadFailures(t *testing.T) {
	readFailure := errors.New("relay inbox transport failed")
	err, attempts := processAutonomousInboxResults(t, []error{readFailure, readFailure, readFailure})
	if !errors.Is(err, readFailure) || attempts != autonomousPollFailureLimit {
		t.Fatalf("poll outcome = %v after %d attempts", err, attempts)
	}
}

// TestAutonomousInboxSuccessResetsFailureCount avoids restarting on isolated transient errors.
func TestAutonomousInboxSuccessResetsFailureCount(t *testing.T) {
	readFailure := errors.New("temporary relay error")
	results := []error{readFailure, nil, readFailure, readFailure, nil, readFailure, readFailure, readFailure}
	err, attempts := processAutonomousInboxResults(t, results)
	if !errors.Is(err, readFailure) || attempts != len(results) {
		t.Fatalf("poll outcome = %v after %d attempts", err, attempts)
	}
}

// TestAutonomousInboxStopsAfterBridgeCancellation prevents polling past MCP shutdown.
func TestAutonomousInboxStopsAfterBridgeCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	assertInboxStopsAfterCancellation(t, ctx, cancel)
}

// processAutonomousInboxResults runs bounded scripted poll outcomes without a relay connection.
func processAutonomousInboxResults(t *testing.T, results []error) (error, int) {
	t.Helper()
	attempts := 0
	poll := func(context.Context) error { attempts++; return results[attempts-1] }
	err := processAutonomousInboxWith(t.Context(), poll, waitWithoutDelay)
	return err, attempts
}

// assertInboxStopsAfterCancellation verifies one final poll then exits on the bridge context.
func assertInboxStopsAfterCancellation(t *testing.T, ctx context.Context, cancel context.CancelFunc) {
	t.Helper()
	attempts := 0
	poll := func(context.Context) error { attempts++; return nil }
	wait := func(context.Context) { cancel() }
	err := processAutonomousInboxWith(ctx, poll, wait)
	if err != nil || attempts != 1 {
		t.Fatalf("poll outcome = %v after %d attempts", err, attempts)
	}
}
