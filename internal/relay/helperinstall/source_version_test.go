// SPDX-License-Identifier: MIT
// Version: 1.0.0

package helperinstall

import (
	"path/filepath"
	"testing"
)

// TestHelperSourceVersionTracksRustSources checks that editing a Rust
// source changes the version, so the helper is rebuilt.
func TestHelperSourceVersionTracksRustSources(t *testing.T) {
	host := newTestHost(t, goRunExecutable)
	host.writeCheckout(testCheckout, "app")
	checkout := VerifiedCheckout{root: testCheckout}
	initial, err := helperSourceVersion(host.files, checkout)
	if err != nil {
		t.Fatal(err)
	}
	host.files.put(filepath.Join(testCheckout, "client", "crypto", "src", "bin", "main.rs"), "fn main() {}\n")
	updated, err := helperSourceVersion(host.files, checkout)
	if err != nil {
		t.Fatal(err)
	}
	if initial == updated {
		t.Fatal("source version did not change after a Rust source edit")
	}
}
