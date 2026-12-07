// SPDX-License-Identifier: MIT
// Version: 1.0.0

package helperinstall

import (
	"errors"
	"path/filepath"
	"testing"
)

// TestBridgeStartUsesCompanionBesideUntrustedModule checks that bridge
// start installs the packaged companion and builds nothing, even when a
// module that looks like a checkout surrounds the working directory.
func TestBridgeStartUsesCompanionBesideUntrustedModule(t *testing.T) {
	host := newTestHost(t, filepath.Join(testBinDir, "agent-relay"))
	host.writeCheckout(testUntrusted, "app")
	host.files.put(host.helper.Companion, "packaged helper")

	installed, err := host.helperInstaller().InstallReleased()
	if err != nil {
		t.Fatal(err)
	}
	host.requireNoBuilds(t)
	if installed.Source != HelperFromCompanion || host.files[installed.Path] != "packaged helper" {
		t.Fatalf("installed = %+v with %q", installed, host.files[installed.Path])
	}
}

// TestBridgeStartKeepsInstalledHelper checks that the installed bridge,
// which has no companion of its own to copy, starts with the installed
// helper.
func TestBridgeStartKeepsInstalledHelper(t *testing.T) {
	host := newTestHost(t, filepath.Join(testHome, ".local", "bin", "agent-relay"))
	host.files.put(filepath.Join(testUntrusted, "go.mod"), "module example.com/unrelated\n")
	host.files.put(host.helper.Destination, "installed helper")

	installed, err := host.helperInstaller().InstallReleased()
	if err != nil {
		t.Fatal(err)
	}
	host.requireNoBuilds(t)
	if installed.Source != HelperFromInstalled || installed.Path != host.helper.Destination {
		t.Fatalf("installed = %+v", installed)
	}
}

// TestBridgeStartWithoutHelperFails checks the error when nothing is
// packaged or installed.
func TestBridgeStartWithoutHelperFails(t *testing.T) {
	host := newTestHost(t, filepath.Join(testBinDir, "agent-relay"))
	if _, err := host.helperInstaller().InstallReleased(); !errors.Is(err, ErrNoReleasedHelper) {
		t.Fatalf("err = %v, want ErrNoReleasedHelper", err)
	}
}

// TestCompanionReplacesStaleSourceVersionMarker checks that a packaged
// helper clears the marker of an earlier source build, so a later checkout
// build is not skipped.
func TestCompanionReplacesStaleSourceVersionMarker(t *testing.T) {
	host := newTestHost(t, filepath.Join(testBinDir, "agent-relay"))
	host.files.put(host.helper.Companion, "packaged helper")
	host.files.put(host.helper.Destination, "old helper")
	host.files.put(host.helper.VersionMarker, "abc\n")

	if _, err := host.helperInstaller().InstallReleased(); err != nil {
		t.Fatal(err)
	}
	if present, _ := host.files.Exists(host.helper.VersionMarker); present {
		t.Fatal("version marker kept after installing the packaged helper")
	}
}
