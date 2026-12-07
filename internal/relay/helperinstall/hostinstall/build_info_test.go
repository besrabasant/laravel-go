// SPDX-License-Identifier: MIT
// Version: 1.0.0

package hostinstall

import (
	"os"
	"path/filepath"
	"testing"
)

// TestSourceCheckoutRootIsThisCheckout checks that a test binary, built
// without -trimpath, reports the checkout that holds this file.
func TestSourceCheckoutRootIsThisCheckout(t *testing.T) {
	root, ok := RuntimeBuildInfo{}.SourceCheckoutRoot()
	if !ok {
		t.Fatal("no source checkout recorded")
	}
	if _, err := os.Stat(filepath.Join(root, "client", "crypto", "Cargo.toml")); err != nil {
		t.Fatalf("root %s is not the checkout: %v", root, err)
	}
}

// TestCheckoutRootIgnoresTrimmedPaths checks that a -trimpath path, which
// is module-relative, yields no checkout.
func TestCheckoutRootIgnoresTrimmedPaths(t *testing.T) {
	trimmed := filepath.Join("app", packageDirectory, "build_info.go")
	if root, ok := checkoutRootFromSourceFile(trimmed); ok {
		t.Fatalf("root = %q from a trimmed path", root)
	}
}
