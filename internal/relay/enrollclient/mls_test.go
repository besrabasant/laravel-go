package enrollclient

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestMLSDatabasePathUsesInstallationScopedFileAndRejectsPathInput(t *testing.T) {
	path, err := MLSDatabasePath("codex-installation-01")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(path) != "codex-installation-01.sqlite3" || !strings.Contains(path, "agent-relay") {
		t.Fatalf("MLSDatabasePath() = %q, want installation-scoped Agent Relay database", path)
	}
	if _, err := MLSDatabasePath("../outside"); err == nil {
		t.Fatal("MLSDatabasePath() accepted a path traversal installation ID")
	}
}
