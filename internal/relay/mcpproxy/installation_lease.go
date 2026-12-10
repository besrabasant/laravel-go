// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"path/filepath"
	"sync"

	"github.com/gofrs/flock"
)

// installationLease elects one bridge process per installation for
// installation-wide relay maintenance, such as restocking KeyPackages. It
// is an exclusive file lock in the watcher directory. The first process to
// ask takes it and keeps it until Release; the kernel releases it when the
// holder exits or is killed (and on an in-place upgrade, since Go opens it
// close-on-exec), so another bridge takes over at its next check. A nil
// lease always holds, so a bridge whose watcher directory is unusable
// keeps doing its own maintenance as before.
type installationLease struct {
	lock *flock.Flock
	mu   sync.Mutex
	held bool
}

// newInstallationMaintenanceLease returns the maintenance lease of the
// installation, or nil when its watcher directory cannot be prepared.
func newInstallationMaintenanceLease(installationID string) *installationLease {
	if installationID == "" {
		return nil
	}
	files, err := prepareAutonomousWatcherFiles(installationID)
	if err != nil {
		return nil
	}
	return newInstallationLease(filepath.Join(filepath.Dir(files.lockPath), installationID+".maintenance.lock"))
}

// newInstallationLease returns a lease on the lock file at path.
func newInstallationLease(path string) *installationLease {
	return &installationLease{lock: flock.New(path)}
}

// Holds reports whether this process holds the lease, taking it when it
// is free. A failure to lock counts as not holding it.
func (lease *installationLease) Holds() bool {
	if lease == nil {
		return true
	}
	lease.mu.Lock()
	defer lease.mu.Unlock()
	if !lease.held {
		lease.held, _ = lease.lock.TryLock()
	}
	return lease.held
}

// Release gives the lease up so another bridge can take it.
func (lease *installationLease) Release() {
	if lease == nil {
		return
	}
	lease.mu.Lock()
	defer lease.mu.Unlock()
	if lease.held {
		_ = lease.lock.Unlock()
		lease.held = false
	}
}
