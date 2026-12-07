// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build unix

package livesession

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// OwnerOnly checks the socket itself (not a symlink to one) and its parent
// directory: both must belong to the current user, and the directory must
// not be writable by group or others, so nobody else can replace the socket.
func (OwnerOnlySocket) OwnerOnly(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("inspect live-session socket: %w", err)
	}
	if info.Mode()&os.ModeSocket == 0 || !ownedByCurrentUser(info) {
		return errSocketNotOwnerOnly
	}
	parent, err := os.Lstat(filepath.Dir(path))
	if err != nil || !parent.IsDir() || !ownedByCurrentUser(parent) || parent.Mode().Perm()&0022 != 0 {
		return errSocketNotOwnerOnly
	}
	return nil
}

// ownedByCurrentUser compares the file owner with the effective user ID.
func ownedByCurrentUser(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Geteuid()
}

// ownerOnlyFile accepts only a regular file (not a symlink) owned by the
// current user with no group or other permissions.
func ownerOnlyFile(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("inspect owner-only file: %w", err)
	}
	if !info.Mode().IsRegular() || !ownedByCurrentUser(info) || info.Mode().Perm()&0077 != 0 {
		return errFileNotOwnerOnly
	}
	return nil
}
