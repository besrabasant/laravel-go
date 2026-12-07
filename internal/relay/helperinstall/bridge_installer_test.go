// SPDX-License-Identifier: MIT
// Version: 1.0.0

package helperinstall

import (
	"context"
	"path/filepath"
	"testing"
)

// TestBridgeInstallRefusesGoRunWithoutCheckout checks that a temporary
// `go run` binary is never copied into place.
func TestBridgeInstallRefusesGoRunWithoutCheckout(t *testing.T) {
	host := newTestHost(t, goRunExecutable)
	host.files.put(goRunExecutable, "temporary bridge")
	host.files.put(host.helper.Destination, "helper")

	if _, err := host.bridgeInstaller().Install(context.Background(), host.helper.Destination, nil); err == nil {
		t.Fatal("go run bridge installed without a verified checkout")
	}
	host.requireNoBuilds(t)
}

// TestBridgeInstallKeepsInstalledBridgeWithoutCheckout checks that refresh
// run from the installed bridge keeps it and only updates the companion.
func TestBridgeInstallKeepsInstalledBridgeWithoutCheckout(t *testing.T) {
	host := newTestHost(t, filepath.Join(testHome, ".local", "bin", "agent-relay"))
	host.files.put(host.bridge.Destination, "installed bridge")
	host.files.put(host.helper.Destination, "helper")

	if _, err := host.bridgeInstaller().Install(context.Background(), host.helper.Destination, nil); err != nil {
		t.Fatal(err)
	}
	host.requireNoBuilds(t)
	if host.files[host.bridge.Destination] != "installed bridge" || host.files[host.bridge.CompanionDestination()] != "helper" {
		t.Fatalf("files = %v", host.files)
	}
}

// TestBridgeInstallCopiesReleaseBinary checks that a release binary is
// copied as the bridge.
func TestBridgeInstallCopiesReleaseBinary(t *testing.T) {
	executable := filepath.Join(testBinDir, "agent-relay")
	host := newTestHost(t, executable)
	host.files.put(executable, "release bridge")
	host.files.put(host.helper.Destination, "helper")

	if _, err := host.bridgeInstaller().Install(context.Background(), host.helper.Destination, nil); err != nil {
		t.Fatal(err)
	}
	if host.files[host.bridge.Destination] != "release bridge" {
		t.Fatalf("bridge = %q", host.files[host.bridge.Destination])
	}
}
