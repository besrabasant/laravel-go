// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build unix

package providersession

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// TestAntigravityPresenceLockHeldMeansOpen holds the presence lock through a
// separate open file, as a running agy would, and expects "open".
func TestAntigravityPresenceLockHeldMeansOpen(t *testing.T) {
	directory := t.TempDir()
	holder := holdTestLock(t, filepath.Join(directory, "conversation-1.lock"))
	probe := NewAntigravityPresenceProbe(directory)
	if open, err := probe.SessionOpen("conversation-1"); err != nil || !open {
		t.Fatalf("held presence lock: open = %v, err = %v", open, err)
	}
	holder.Close()
	if open, err := probe.SessionOpen("conversation-1"); err != nil || open {
		t.Fatalf("released presence lock: open = %v, err = %v", open, err)
	}
}

// TestAntigravityPresenceProbeNeverCreatesLocks leaves a missing marker
// missing and reports it as not open.
func TestAntigravityPresenceProbeNeverCreatesLocks(t *testing.T) {
	directory := t.TempDir()
	if open, err := NewAntigravityPresenceProbe(directory).SessionOpen("absent"); err != nil || open {
		t.Fatalf("missing presence lock: open = %v, err = %v", open, err)
	}
	if _, err := os.Stat(filepath.Join(directory, "absent.lock")); !os.IsNotExist(err) {
		t.Fatal("probe created a presence lock file")
	}
}

// holdTestLock creates path and holds an exclusive flock on it until the
// returned file is closed.
func holdTestLock(t *testing.T, path string) *os.File {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { file.Close() })
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	return file
}
