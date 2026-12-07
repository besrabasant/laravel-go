// SPDX-License-Identifier: MIT
// Version: 1.0.0

package procfs

import (
	"os"
	"path/filepath"

	"app/internal/relay/processdoctor"
	"app/internal/relay/providersession"
)

// NewSystemDoctorPorts wires the doctor to this machine's /proc, the
// current user's Antigravity presence directory, and the Agent Relay
// watcher directory in the user cache.
func NewSystemDoctorPorts() (processdoctor.DoctorPorts, error) {
	table, err := NewLinuxProcessTable("/proc")
	if err != nil {
		return processdoctor.DoctorPorts{}, err
	}
	locks, err := newUserLockTable()
	if err != nil {
		return processdoctor.DoctorPorts{}, err
	}
	return processdoctor.DoctorPorts{
		Processes: table, Identity: table, Signals: NewPidfdSignaller(table),
		Locks: locks, Clock: SystemClock{},
	}, nil
}

// newUserLockTable locates the lock directories for the current user.
func newUserLockTable() (LinuxLockTable, error) {
	presence, err := providersession.AntigravityPresenceDirectory()
	if err != nil {
		return LinuxLockTable{}, err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return LinuxLockTable{}, err
	}
	watcher := filepath.Join(cache, "agent-relay", "watcher")
	return NewLinuxLockTable("/proc/locks", presence, watcher), nil
}
