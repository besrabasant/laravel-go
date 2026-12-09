// SPDX-License-Identifier: MIT
// Version: 1.0.0

package standalone

import (
	"os"
	"path/filepath"
)

// OSFiles (adapter) is the real file system. Private files are readable by
// their owner only.
type OSFiles struct{}

// Exists reports whether path exists.
func (OSFiles) Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// ReadFile reads path.
func (OSFiles) ReadFile(path string) ([]byte, error) { return os.ReadFile(path) }

// WriteFile writes path, creating its folders.
func (OSFiles) WriteFile(path string, data []byte, private bool) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if private {
		mode = 0o600
	}
	return os.WriteFile(path, data, mode)
}

// RemoveAll removes path and everything under it.
func (OSFiles) RemoveAll(path string) error { return os.RemoveAll(path) }
