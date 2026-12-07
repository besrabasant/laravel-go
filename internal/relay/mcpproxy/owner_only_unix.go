// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build unix

package mcpproxy

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

// errNotOwnerOnly refuses a watcher file or directory another user owns or
// could read or write.
var errNotOwnerOnly = errors.New("not an owner-only path of the current user")

// secureWatcherDirectory accepts the watcher directory only as a real
// directory (not a symlink) owned by the current user, tightening it to
// 0700 when an earlier version or the umask left it looser.
func secureWatcherDirectory(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("inspect autonomous watcher directory: %w", err)
	}
	if !info.IsDir() || !ownedByCurrentUser(info) {
		return fmt.Errorf("autonomous watcher directory %s: %w", path, errNotOwnerOnly)
	}
	if info.Mode().Perm() == 0700 {
		return nil
	}
	if err := os.Chmod(path, 0700); err != nil {
		return fmt.Errorf("restrict autonomous watcher directory: %w", err)
	}
	return confirmOwnerOnlyDirectory(path)
}

// confirmOwnerOnlyDirectory re-checks the directory after tightening it.
func confirmOwnerOnlyDirectory(path string) error {
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || !ownedByCurrentUser(info) || info.Mode().Perm() != 0700 {
		return fmt.Errorf("autonomous watcher directory %s: %w", path, errNotOwnerOnly)
	}
	return nil
}

// checkOwnerOnlyFile accepts only a regular file (not a symlink) owned by
// the current user without group or other permissions.
func checkOwnerOnlyFile(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || !ownedByCurrentUser(info) || info.Mode().Perm()&0077 != 0 {
		return fmt.Errorf("%s: %w", path, errNotOwnerOnly)
	}
	return nil
}

// isOwnerOnlyDirectory reports, without changing anything, whether path is a
// real directory of the current user with mode 0700.
func isOwnerOnlyDirectory(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.IsDir() && ownedByCurrentUser(info) && info.Mode().Perm() == 0700
}

// ownedByCurrentUser compares the owner with the effective user ID.
func ownedByCurrentUser(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Geteuid()
}
