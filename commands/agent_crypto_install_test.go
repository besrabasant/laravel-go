package commands

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCryptoHelperSourceVersionTracksRustSourcesAndLockfile(t *testing.T) {
	root := t.TempDir()
	cryptoRoot := filepath.Join(root, "client", "crypto")
	for name, content := range map[string]string{
		"Cargo.toml":      "[package]\nname = \"agent-relay-crypto\"\n",
		"Cargo.lock":      "version = 4\n",
		"src/lib.rs":      "pub fn version() -> u8 { 1 }\n",
		"src/bin/main.rs": "fn main() {}\n",
	} {
		path := filepath.Join(cryptoRoot, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}

	initial, err := cryptoHelperSourceVersion(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cryptoRoot, "src", "bin", "main.rs"), []byte("fn main() { println!(\"updated\"); }\n"), 0600); err != nil {
		t.Fatal(err)
	}
	updated, err := cryptoHelperSourceVersion(root)
	if err != nil {
		t.Fatal(err)
	}
	if initial == updated {
		t.Fatal("crypto helper source version did not change after a Rust source edit")
	}
}
