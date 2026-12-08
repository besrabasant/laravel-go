// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import "github.com/gofrs/flock"

// WatcherPresence reports whether a watch command follows the offer file
// right now. Adapter: [FileLockPresence].
type WatcherPresence interface {
	Watching() bool
}

// FileLockPresence is present while a watch command holds a shared lock on
// path. Checking takes the exclusive lock for an instant, which succeeds
// only when no watcher holds the shared one. A lock that cannot be checked
// counts as present, so an error never skips an open session; the claim
// timeout still applies then.
type FileLockPresence struct {
	path string
}

// NewFileLockPresence checks the lock file at path.
func NewFileLockPresence(path string) FileLockPresence {
	return FileLockPresence{path: path}
}

// Watching reports whether a watcher holds the lock.
func (presence FileLockPresence) Watching() bool {
	lock := flock.New(presence.path)
	free, err := lock.TryLock()
	if err != nil {
		return true
	}
	if free {
		_ = lock.Unlock()
	}
	return !free
}

// HoldWatcherLock takes the shared lock a watch command holds while it runs;
// it reports false when the lock is taken exclusively at that moment, in
// which case the caller tries again. Release it with Unlock.
func HoldWatcherLock(path string) (*flock.Flock, bool, error) {
	lock := flock.New(path)
	held, err := lock.TryRLock()
	return lock, held, err
}
