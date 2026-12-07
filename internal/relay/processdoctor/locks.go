// SPDX-License-Identifier: MIT
// Version: 1.0.0

package processdoctor

// LockKind names a lock file family the doctor reports.
type LockKind int

const (
	// LockAntigravityPresence is the Antigravity CLI's per-conversation
	// presence lock; a holder makes agy report "Conversation already open".
	LockAntigravityPresence LockKind = iota
	// LockRelayWatcher is the Agent Relay per-installation watcher lock;
	// its holder is the one bridge that runs reply turns.
	LockRelayWatcher
)

// HeldLock is one lock file and the process holding it.
type HeldLock struct {
	Kind LockKind
	// Name is the Antigravity conversation ID or the [InstallationHash].
	Name string
	// Holder is the holding process, or 0 when the file is not locked.
	Holder ProcessID
}

// Held reports whether a process holds the lock.
func (lock HeldLock) Held() bool {
	return lock.Holder > 0
}
