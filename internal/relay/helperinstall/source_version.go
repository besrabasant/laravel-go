// SPDX-License-Identifier: MIT
// Version: 1.0.0

package helperinstall

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"sort"
)

// SourceVersion is the SHA-256 over the helper crate's manifest, lockfile,
// optional build script, and every file under src. A helper built from the
// same sources is not rebuilt. The hash format matches the version markers
// written by earlier releases.
type SourceVersion string

// helperSourceVersion hashes the helper crate below checkout.
func helperSourceVersion(files CheckoutReader, checkout VerifiedCheckout) (SourceVersion, error) {
	crateRoot := filepath.Join(checkout.Root(), "client", "crypto")
	paths, err := helperSourcePaths(files, crateRoot)
	if err != nil {
		return "", err
	}
	return hashSources(files, crateRoot, paths)
}

// hashSources hashes each path's crate-relative name and content.
func hashSources(files CheckoutReader, crateRoot string, paths []string) (SourceVersion, error) {
	hash := sha256.New()
	for _, path := range paths {
		content, err := files.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("read MLS helper source: %w", err)
		}
		relative, err := filepath.Rel(crateRoot, path)
		if err != nil {
			return "", fmt.Errorf("name MLS helper source: %w", err)
		}
		writeHashEntry(hash.Write, filepath.ToSlash(relative), content)
	}
	return SourceVersion(hex.EncodeToString(hash.Sum(nil))), nil
}

// helperSourcePaths lists the hashed files in a stable order.
func helperSourcePaths(files CheckoutReader, crateRoot string) ([]string, error) {
	paths := []string{filepath.Join(crateRoot, "Cargo.toml"), filepath.Join(crateRoot, "Cargo.lock")}
	buildScript := filepath.Join(crateRoot, "build.rs")
	if present, err := files.Exists(buildScript); err != nil {
		return nil, fmt.Errorf("inspect MLS helper build script: %w", err)
	} else if present {
		paths = append(paths, buildScript)
	}
	sources, err := files.ListFiles(filepath.Join(crateRoot, "src"))
	if err != nil {
		return nil, fmt.Errorf("scan MLS helper source: %w", err)
	}
	paths = append(paths, sources...)
	sort.Strings(paths)
	return paths, nil
}

// writeHashEntry adds one name and content pair, each NUL-terminated.
func writeHashEntry(write func([]byte) (int, error), name string, content []byte) {
	_, _ = write([]byte(name))
	_, _ = write([]byte{0})
	_, _ = write(content)
	_, _ = write([]byte{0})
}
