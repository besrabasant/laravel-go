// SPDX-License-Identifier: MIT
// Version: 1.0.0

package hostinstall

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestInstallExecutableIsOwnerExecutable checks the copy's content and, on
// Unix, its execute bit.
func TestInstallExecutableIsOwnerExecutable(t *testing.T) {
	directory := t.TempDir()
	source := filepath.Join(directory, "built", "agent-relay-crypto")
	destination := filepath.Join(directory, "installed", "agent-relay-crypto")
	if err := (OSFiles{}).WriteFileAtomic(source, []byte("current helper")); err != nil {
		t.Fatal(err)
	}
	if err := (OSFiles{}).InstallExecutable(source, destination); err != nil {
		t.Fatal(err)
	}
	if !(OSFiles{}).SameContent(source, destination) {
		t.Fatal("installed copy differs from its source")
	}
	if info, err := os.Stat(destination); runtime.GOOS != "windows" && (err != nil || info.Mode().Perm() != 0700) {
		t.Fatalf("installed file = %v, %v; want mode 0700", info, err)
	}
}
