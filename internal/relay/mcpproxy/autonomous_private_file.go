// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"fmt"
	"os"
	"path/filepath"
)

// writeOwnerOnlyFile atomically replaces path with data readable only by the
// current user. Readers see the old or the new contents, never a partial file.
func writeOwnerOnlyFile(path string, data []byte) error {
	temporary, err := os.CreateTemp(filepath.Dir(path), ".relay-state-*")
	if err != nil {
		return fmt.Errorf("create %s: %w", filepath.Base(path), err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	return writeOwnerOnlyTemporary(temporary, temporaryPath, path, data)
}

// writeOwnerOnlyTemporary protects, syncs, and installs one snapshot.
func writeOwnerOnlyTemporary(temporary *os.File, temporaryPath, path string, data []byte) error {
	if err := temporary.Chmod(0600); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("protect %s: %w", filepath.Base(path), err)
	}
	if _, err := temporary.Write(data); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("write %s: %w", filepath.Base(path), err)
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("sync %s: %w", filepath.Base(path), err)
	}
	return installOwnerOnlyTemporary(temporary, temporaryPath, path)
}

// installOwnerOnlyTemporary closes a synced snapshot before atomically renaming it.
func installOwnerOnlyTemporary(temporary *os.File, temporaryPath, path string) error {
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close %s: %w", filepath.Base(path), err)
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return fmt.Errorf("install %s: %w", filepath.Base(path), err)
	}
	return nil
}
