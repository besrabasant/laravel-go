// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build unix

package livesession

import (
	"fmt"
	"os"
	"path/filepath"
)

// Resolve accepts an owner-only socket directly, or one symlink to it. The
// link must belong to the current user in a directory only the user can
// write, and its target must itself pass [OwnerOnlySocket.OwnerOnly]: an
// owner-only socket (not another link) in a directory no other user can
// write. It returns the path to dial, so the link is read only once.
//
// Example: ~/.codex/app-server-control/app-server-control.sock ->
// /tmp/codex-daemon-1000/4aa2... returns the target.
func (LinkedOwnerOnlySocket) Resolve(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", fmt.Errorf("inspect socket: %w", err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return path, OwnerOnlySocket{}.OwnerOnly(path)
	}
	target, err := linkTarget(path, info)
	if err != nil {
		return "", err
	}
	return target, OwnerOnlySocket{}.OwnerOnly(target)
}

// linkTarget reads a symlink only when the user owns it and its directory,
// and that directory is not writable by group or others.
func linkTarget(path string, info os.FileInfo) (string, error) {
	parent, err := os.Lstat(filepath.Dir(path))
	if err != nil || !ownedByCurrentUser(info) || !parent.IsDir() || !ownedByCurrentUser(parent) || parent.Mode().Perm()&0022 != 0 {
		return "", errSocketNotOwnerOnly
	}
	target, err := os.Readlink(path)
	if err != nil {
		return "", fmt.Errorf("read socket link: %w", err)
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(path), target)
	}
	return filepath.Clean(target), nil
}
