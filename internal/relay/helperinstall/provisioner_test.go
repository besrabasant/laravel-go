// SPDX-License-Identifier: MIT
// Version: 1.0.0

package helperinstall

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

// goRunExecutable is where `go run` places its temporary binary.
var goRunExecutable = filepath.Join(testTempDir, "go-build1", "b001", "exe", "agent-relay")

// TestUserRunInstallBuildsFromVerifiedCheckout checks that enrollment run
// inside the checkout the binary was built from builds and installs both the
// helper and the bridge there.
func TestUserRunInstallBuildsFromVerifiedCheckout(t *testing.T) {
	host := newTestHost(t, goRunExecutable)
	host.writeCheckout(testCheckout, "app")

	provisioned, err := host.provisioner(filepath.Join(testCheckout, "commands")).ProvisionHelper(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	bridge, err := host.bridgeInstaller().Install(context.Background(), provisioned.Helper.Path, provisioned.Checkout)
	if err != nil {
		t.Fatal(err)
	}
	host.requireCheckoutBuild(t, provisioned, bridge)
}

// requireCheckoutBuild checks that both executables were built in the
// checkout and the built helper sits beside the built bridge.
func (host *testHost) requireCheckoutBuild(t *testing.T, provisioned Provisioning, bridge string) {
	t.Helper()
	if provisioned.Helper.Source != HelperFromCheckout || host.files[bridge] != "built bridge" {
		t.Fatalf("provisioned = %+v, bridge = %q", provisioned, host.files[bridge])
	}
	if len(host.runner.calls) != 2 || !strings.HasPrefix(host.runner.calls[0], testCheckout+": cargo build") {
		t.Fatalf("calls = %q", host.runner.calls)
	}
	if host.files[host.bridge.CompanionDestination()] != "built helper" {
		t.Fatal("built helper was not placed beside the bridge")
	}
}

// TestUserRunInstallSkipsRebuildOfSameSources checks the version marker.
func TestUserRunInstallSkipsRebuildOfSameSources(t *testing.T) {
	host := newTestHost(t, goRunExecutable)
	host.writeCheckout(testCheckout, "app")
	for range 2 {
		if _, err := host.provisioner(testCheckout).ProvisionHelper(context.Background(), ""); err != nil {
			t.Fatal(err)
		}
	}
	if len(host.runner.calls) != 1 {
		t.Fatalf("calls = %q, want one build", host.runner.calls)
	}
}

// TestUserRunInstallRefusesUntrustedWorkingDirectory checks that a module
// copied to look like a checkout is not built from; the packaged helper is
// used and the notice explains how to build from source.
func TestUserRunInstallRefusesUntrustedWorkingDirectory(t *testing.T) {
	host := newTestHost(t, filepath.Join(testBinDir, "agent-relay"))
	host.writeCheckout(testUntrusted, "app")
	host.files.put(host.helper.Companion, "packaged helper")

	provisioned, err := host.provisioner(testUntrusted).ProvisionHelper(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	host.requireNoBuilds(t)
	if provisioned.Checkout != nil || provisioned.Helper.Source != HelperFromCompanion {
		t.Fatalf("provisioned = %+v", provisioned)
	}
	if !strings.Contains(provisioned.Notice, "not the checkout this binary was built from") || !strings.Contains(provisioned.Notice, "--source") {
		t.Fatalf("notice = %q", provisioned.Notice)
	}
}

// TestUserRunInstallIgnoresUnrelatedModule checks that an unrelated Go
// module without the helper crate does not stop the install.
func TestUserRunInstallIgnoresUnrelatedModule(t *testing.T) {
	host := newTestHost(t, filepath.Join(testHome, ".local", "bin", "agent-relay"))
	host.files.put(filepath.Join(testCheckout, "go.mod"), "module app\n")
	host.files.put(host.helper.Destination, "installed helper")

	provisioned, err := host.provisioner(testCheckout).ProvisionHelper(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	host.requireNoBuilds(t)
	if provisioned.Helper.Source != HelperFromInstalled || !strings.Contains(provisioned.Notice, "Cargo.toml") {
		t.Fatalf("provisioned = %+v", provisioned)
	}
}

// TestUserRunInstallBuildsFromExplicitSource checks --source for a binary
// that records no checkout, such as the installed -trimpath bridge.
func TestUserRunInstallBuildsFromExplicitSource(t *testing.T) {
	host := newTestHost(t, filepath.Join(testHome, ".local", "bin", "agent-relay"))
	host.build.root = ""
	host.writeCheckout(testCheckout, "app")

	provisioned, err := host.provisioner(testUntrusted).ProvisionHelper(context.Background(), testCheckout)
	if err != nil {
		t.Fatal(err)
	}
	if provisioned.Checkout == nil || provisioned.Checkout.Root() != testCheckout || len(host.runner.calls) != 1 {
		t.Fatalf("provisioned = %+v, calls = %q", provisioned, host.runner.calls)
	}
}

// TestUserRunInstallRejectsUnverifiedExplicitSource checks that a --source
// directory failing verification is an error, not a silent fallback.
func TestUserRunInstallRejectsUnverifiedExplicitSource(t *testing.T) {
	host := newTestHost(t, filepath.Join(testBinDir, "agent-relay"))
	host.writeCheckout(testUntrusted, "example.com/other")
	host.files.put(host.helper.Companion, "packaged helper")

	_, err := host.provisioner(testCheckout).ProvisionHelper(context.Background(), testUntrusted)
	if err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("err = %v", err)
	}
	host.requireNoBuilds(t)
}

// TestUserRunInstallWithoutAnyHelperExplainsBoth checks that the final
// error carries the rejected checkout's reason and the build hint.
func TestUserRunInstallWithoutAnyHelperExplainsBoth(t *testing.T) {
	host := newTestHost(t, filepath.Join(testBinDir, "agent-relay"))
	host.writeCheckout(testUntrusted, "app")

	_, err := host.provisioner(testUntrusted).ProvisionHelper(context.Background(), "")
	if err == nil || !strings.Contains(err.Error(), BuildHint) || !strings.Contains(err.Error(), "built from") {
		t.Fatalf("err = %v", err)
	}
	host.requireNoBuilds(t)
}
