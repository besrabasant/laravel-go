// SPDX-License-Identifier: MIT
// Version: 1.0.0

package helperinstall

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
)

// fakeWorkingDirectory reports a fixed directory.
type fakeWorkingDirectory string

// Getwd returns the fixed directory.
func (directory fakeWorkingDirectory) Getwd() (string, error) { return string(directory), nil }

// fakeBuildInfo describes a binary with a fixed module and, when root is
// non-empty, a recorded source checkout.
type fakeBuildInfo struct {
	module string // Main module path.
	root   string // Compile-time checkout, or "" for a -trimpath build.
}

// MainModulePath returns the fixed module path.
func (info fakeBuildInfo) MainModulePath() string { return info.module }

// SourceCheckoutRoot returns the fixed root when one is set.
func (info fakeBuildInfo) SourceCheckoutRoot() (string, bool) { return info.root, info.root != "" }

// memoryFiles is an in-memory CheckoutReader and ExecutableStore. Paths are
// cleaned; directories exist implicitly when a file lies below them.
type memoryFiles map[string]string

// put stores content at path.
func (files memoryFiles) put(path, content string) { files[filepath.Clean(path)] = content }

// ReadFile returns the stored content or fs.ErrNotExist.
func (files memoryFiles) ReadFile(path string) ([]byte, error) {
	content, ok := files[filepath.Clean(path)]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return []byte(content), nil
}

// Exists reports a stored file or an implied directory.
func (files memoryFiles) Exists(path string) (bool, error) {
	path = filepath.Clean(path)
	if _, ok := files[path]; ok {
		return true, nil
	}
	return len(files.below(path)) > 0, nil
}

// ResolvePath cleans path; the fake has no symbolic links.
func (files memoryFiles) ResolvePath(path string) (string, error) { return filepath.Clean(path), nil }

// ListFiles returns the stored files below directory.
func (files memoryFiles) ListFiles(directory string) ([]string, error) {
	return files.below(filepath.Clean(directory)), nil
}

// below returns the sorted stored paths under directory.
func (files memoryFiles) below(directory string) []string {
	var paths []string
	for path := range files {
		if strings.HasPrefix(path, directory+string(filepath.Separator)) {
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)
	return paths
}

// SameContent compares two stored files.
func (files memoryFiles) SameContent(left, right string) bool {
	leftContent, leftOK := files[filepath.Clean(left)]
	rightContent, rightOK := files[filepath.Clean(right)]
	return leftOK && rightOK && leftContent == rightContent
}

// InstallExecutable copies a stored file.
func (files memoryFiles) InstallExecutable(source, destination string) error {
	content, ok := files[filepath.Clean(source)]
	if !ok {
		return errors.New("missing " + source)
	}
	files.put(destination, content)
	return nil
}

// WriteFileAtomic stores content.
func (files memoryFiles) WriteFileAtomic(path string, content []byte) error {
	files.put(path, string(content))
	return nil
}

// Remove deletes a stored file.
func (files memoryFiles) Remove(path string) error {
	delete(files, filepath.Clean(path))
	return nil
}

// ReserveTemporaryPath returns a fixed name in directory.
func (files memoryFiles) ReserveTemporaryPath(directory string) (string, error) {
	return filepath.Join(directory, ".build-output"), nil
}

// recordingRunner records build commands and, like a successful build,
// writes the output each one would produce.
type recordingRunner struct {
	files memoryFiles // Receives build outputs.
	calls []string    // "directory: program args" per run.
}

// Run records the call and writes the build output.
func (runner *recordingRunner) Run(_ context.Context, directory, program string, args ...string) error {
	runner.calls = append(runner.calls, directory+": "+program+" "+strings.Join(args, " "))
	switch program {
	case "cargo":
		runner.files.put(filepath.Join(directory, "client", "crypto", "target", "release", HelperPackageName), "built helper")
	case "go":
		runner.files.put(args[3], "built bridge")
	}
	return nil
}
