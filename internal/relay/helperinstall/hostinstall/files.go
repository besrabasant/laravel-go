// SPDX-License-Identifier: MIT
// Version: 1.0.0

package hostinstall

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// OSFiles implements helperinstall.CheckoutReader and
// helperinstall.ExecutableStore on the local filesystem. Created
// directories and files are owner-only.
type OSFiles struct{}

// ReadFile returns os.ReadFile.
func (OSFiles) ReadFile(path string) ([]byte, error) { return os.ReadFile(path) }

// Remove deletes path; a missing path is not an error.
func (OSFiles) Remove(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Exists reports whether path exists; errors other than "not found" are
// returned.
func (OSFiles) Exists(path string) (bool, error) {
	_, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// ResolvePath returns path made absolute with symbolic links resolved.
func (OSFiles) ResolvePath(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(absolute)
}

// ListFiles returns every regular file below directory.
func (OSFiles) ListFiles(directory string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && entry.Type().IsRegular() {
			files = append(files, path)
		}
		return err
	})
	return files, err
}

// SameContent reports whether both files exist with equal SHA-256 hashes.
func (OSFiles) SameContent(left, right string) bool {
	leftHash, leftErr := fileHash(left)
	rightHash, rightErr := fileHash(right)
	return leftErr == nil && rightErr == nil && leftHash == rightHash
}

// ReserveTemporaryPath returns an unused path in directory; the file is not
// left behind.
func (OSFiles) ReserveTemporaryPath(directory string) (string, error) {
	if err := os.MkdirAll(directory, 0700); err != nil {
		return "", fmt.Errorf("create installation directory: %w", err)
	}
	file, err := os.CreateTemp(directory, ".agent-relay-build-*")
	if err != nil {
		return "", err
	}
	path := file.Name()
	_ = file.Close()
	return path, os.Remove(path)
}

// fileHash returns the SHA-256 of a file's content.
func fileHash(path string) ([sha256.Size]byte, error) {
	var sum [sha256.Size]byte
	file, err := os.Open(path)
	if err != nil {
		return sum, err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return sum, err
	}
	copy(sum[:], hash.Sum(nil))
	return sum, nil
}
