// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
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
