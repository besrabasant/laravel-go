// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build unix

package providersession

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
)

// fileLockHeld reports whether another open file description holds a flock
// on path. It opens the existing file read-only, tries a non-blocking
// exclusive lock, and releases it at once, so a provider starting at the same
// moment is delayed by microseconds at most. A missing file is not held.
func fileLockHeld(path string) (bool, error) {
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer file.Close()
	return lockHeldByOther(file)
}

// lockHeldByOther tries a non-blocking exclusive lock on an open file and
// releases it immediately when it was granted.
func lockHeldByOther(file *os.File) (bool, error) {
	err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return false, syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
}
