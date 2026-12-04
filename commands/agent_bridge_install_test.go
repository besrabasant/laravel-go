package commands

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestInstallAgentCryptoCompanionKeepsHelperBesideBridge(t *testing.T) {
	directory := t.TempDir()
	bridgePath := filepath.Join(directory, "agent-relay")
	helperPath := filepath.Join(directory, "built", "agent-relay-crypto")
	if err := os.MkdirAll(filepath.Dir(helperPath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(helperPath, []byte("current helper"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := installAgentCryptoCompanion(bridgePath, helperPath); err != nil {
		t.Fatal(err)
	}
	name := "agent-relay-crypto"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	installedPath := filepath.Join(directory, name)
	installed, err := os.ReadFile(installedPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(installed) != "current helper" {
		t.Fatalf("installed helper = %q", installed)
	}
	info, err := os.Stat(installedPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0100 == 0 {
		t.Fatalf("installed helper permissions = %v, want executable", info.Mode().Perm())
	}
}
