// SPDX-License-Identifier: MIT
// Version: 1.0.0

package hostupdate

import (
	"os"
	"path/filepath"
	"testing"
)

// TestReplaceExecutableSwapsTheFileWhole leaves an executable with the new
// bytes and no temporary file behind.
func TestReplaceExecutableSwapsTheFileWhole(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bin", "agent-relay")
	for _, content := range []string{"old", "new"} {
		if err := replaceExecutable(path, []byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	data, _ := os.ReadFile(path)
	info, _ := os.Stat(path)
	if _, err := os.Stat(path + ".new"); string(data) != "new" || info.Mode().Perm()&0o100 == 0 || err == nil {
		t.Fatalf("content %q, mode %v, temporary left: %v", data, info.Mode(), err == nil)
	}
}
