// SPDX-License-Identifier: MIT
// Version: 1.0.0

package procfs

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"

	"app/internal/relay/processdoctor"
)

// TestLocksMatchesHoldersByDeviceAndInode lists the held presence lock,
// skips the free one and the waiter line, and hashes watcher names.
func TestLocksMatchesHoldersByDeviceAndInode(t *testing.T) {
	locks, err := newFakeLockTable(t).Locks()
	if err != nil {
		t.Fatal(err)
	}
	want := []processdoctor.HeldLock{
		{Kind: processdoctor.LockAntigravityPresence, Name: "conv-held", Holder: 4242},
		{Kind: processdoctor.LockRelayWatcher, Name: string(processdoctor.HashInstallationID("account"))},
	}
	if len(locks) != len(want) || locks[0] != want[0] || locks[1] != want[1] {
		t.Fatalf("locks = %+v, want %+v", locks, want)
	}
}

// newFakeLockTable creates a held and a free presence lock, a watcher lock
// with its state file, and a /proc/locks naming the held lock and a waiter.
func newFakeLockTable(t *testing.T) LinuxLockTable {
	presence, watcher := t.TempDir(), t.TempDir()
	held, free := touchLockFile(t, presence, "conv-held.lock"), touchLockFile(t, presence, "conv-free.lock")
	touchLockFile(t, watcher, "account.lock")
	touchLockFile(t, watcher, "account.lock.json")
	locksPath := filepath.Join(t.TempDir(), "locks")
	writeFakeFile(t, locksPath, procLocksLine("1:", 4242, held)+procLocksLine("1: ->", 4343, free))
	return NewLinuxLockTable(locksPath, presence, watcher)
}

// touchLockFile creates an empty file and returns its stat data.
func touchLockFile(t *testing.T, directory, name string) *syscall.Stat_t {
	t.Helper()
	path := filepath.Join(directory, name)
	writeFakeFile(t, path, "")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Sys().(*syscall.Stat_t)
}

// procLocksLine renders one /proc/locks entry for a file.
func procLocksLine(prefix string, pid int, stat *syscall.Stat_t) string {
	return fmt.Sprintf("%s FLOCK  ADVISORY  WRITE %d %02x:%02x:%d 0 EOF\n", prefix, pid, unix.Major(stat.Dev), unix.Minor(stat.Dev), stat.Ino)
}
