// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build unix

package mcpproxy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"app/internal/relay/livesession"
)

// longWatcherDirectory is a watcher directory far longer than a Unix socket
// path may be.
var longWatcherDirectory = filepath.Join("/home", strings.Repeat("u", 120), ".cache", "agent-relay", "watcher")

// TestLiveSocketsUseAShortRuntimeDirectory keeps the socket within the
// limit under a long cache path when the runtime directory is usable.
func TestLiveSocketsUseAShortRuntimeDirectory(t *testing.T) {
	runtime, err := os.MkdirTemp("", "rt")
	if err != nil || os.Chmod(runtime, 0700) != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(runtime) })
	t.Setenv(runtimeDirectoryVariable, runtime)
	path := newAutonomousWatcherFiles(longWatcherDirectory, "installation-1").liveSocketPath(4242)
	if filepath.Dir(path) != filepath.Join(runtime, "agent-relay") || livesession.CheckSocketPath(path) != nil {
		t.Fatalf("socket path %s", path)
	}
}

// TestLiveSocketsStayInTheWatcherDirectoryOtherwise ignores a runtime
// directory that is unset, relative, or open to others.
func TestLiveSocketsStayInTheWatcherDirectoryOtherwise(t *testing.T) {
	open, err := os.MkdirTemp("", "rt")
	if err != nil || os.Chmod(open, 0755) != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(open) })
	for _, runtime := range []string{"", "relative/run", open} {
		if directory := liveSocketDirectory(runtime, longWatcherDirectory); directory != longWatcherDirectory {
			t.Errorf("runtime %q gave %s", runtime, directory)
		}
	}
}
