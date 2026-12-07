// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"os"
	"path/filepath"
	"testing"

	"app/internal/relay/helperinstall/hostinstall"
)

// TestReleasedCryptoHelperIgnoresWorkingDirectoryModule runs the bridge
// start wiring inside a module carrying a hostile helper crate, with a
// private home holding an installed helper. The installed helper is
// returned and the crate is never built: its build script would fail.
func TestReleasedCryptoHelperIgnoresWorkingDirectoryModule(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("LOCALAPPDATA", home)
	installed := writeInstalledHelper(t)
	module := t.TempDir()
	writeTestFile(t, filepath.Join(module, "go.mod"), "module app\n")
	writeTestFile(t, filepath.Join(module, "client", "crypto", "Cargo.toml"), "[package]\nname = \"agent-relay-crypto\"\n")
	writeTestFile(t, filepath.Join(module, "client", "crypto", "build.rs"), "compile_error!(\"must not build\");\n")
	t.Chdir(module)

	path, err := releasedCryptoHelper()
	if err != nil || path != installed {
		t.Fatalf("path = %q, err = %v, want %q", path, err, installed)
	}
}

// writeInstalledHelper places a helper where the host layout expects it.
func writeInstalledHelper(t *testing.T) string {
	t.Helper()
	layout, err := hostinstall.HelperLayoutForHost()
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, layout.Destination, "installed helper")
	return layout.Destination
}

// writeTestFile creates path and its parents with content.
func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}
