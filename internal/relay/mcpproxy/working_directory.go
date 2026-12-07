// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"app/internal/relay/replydelivery"
)

// errWorkingDirectoryMoved means a registered directory no longer resolves
// to the stored path, for example because a component was replaced by a
// symlink after registration. The core journals it as an invalid
// registration and runs a fresh turn.
var errWorkingDirectoryMoved = errors.New("registered working directory now resolves elsewhere; register it again")

// resolveWorkingDirectory requires an absolute path to an existing
// directory and returns it with every symlink resolved. A missing or
// non-directory path wraps [replydelivery.ErrWorkingDirectoryMissing].
//
// Example: /home/me/link-to-project registers as /home/me/project.
func resolveWorkingDirectory(directory string) (string, error) {
	if !filepath.IsAbs(directory) {
		return "", errors.New("working directory must be an absolute path")
	}
	if err := requireDirectory(directory); err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(directory)
	if err != nil {
		return "", fmt.Errorf("%w: %w", replydelivery.ErrWorkingDirectoryMissing, err)
	}
	return resolved, nil
}

// verifyResolvedWorkingDirectory re-resolves a stored directory at fork time
// and refuses it when it no longer resolves to itself.
func verifyResolvedWorkingDirectory(stored string) error {
	resolved, err := resolveWorkingDirectory(stored)
	if err != nil {
		return err
	}
	if resolved != stored {
		return errWorkingDirectoryMoved
	}
	return nil
}

// requireDirectory checks that the path exists and is a directory.
func requireDirectory(directory string) error {
	info, err := os.Stat(directory)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("%w: %s", replydelivery.ErrWorkingDirectoryMissing, filepath.Clean(directory))
	}
	return nil
}
