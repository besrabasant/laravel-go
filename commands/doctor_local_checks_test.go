// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"os"
	"path/filepath"
	"testing"
)

// TestExecutableFileNeedsAnExecutableRegularFile rejects missing paths,
// directories and files without an execute bit.
func TestExecutableFileNeedsAnExecutableRegularFile(t *testing.T) {
	directory := t.TempDir()
	program := filepath.Join(directory, "bridge")
	text := filepath.Join(directory, "notes")
	_ = os.WriteFile(program, []byte("#!/bin/sh\n"), 0o755)
	_ = os.WriteFile(text, []byte("x"), 0o644)
	if !executableFile(program) || executableFile(text) || executableFile(directory) || executableFile("") {
		t.Fatal("executableFile misjudged a path")
	}
}
