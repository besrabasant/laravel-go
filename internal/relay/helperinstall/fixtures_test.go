// SPDX-License-Identifier: MIT
// Version: 1.0.0

package helperinstall

import (
	"path/filepath"
	"testing"
)

// Fixed paths shared by the tests.
var (
	testCheckout  = filepath.FromSlash("/src/agent-relay")
	testUntrusted = filepath.FromSlash("/work/untrusted")
	testHome      = filepath.FromSlash("/home/user")
	testBinDir    = filepath.FromSlash("/opt/agent-relay")
	testTempDir   = filepath.FromSlash("/tmp")
)

// testHost bundles the fakes behind every port.
type testHost struct {
	files  memoryFiles      // Filesystem.
	runner *recordingRunner // Build commands.
	build  fakeBuildInfo    // Running binary.
	helper HelperLayout     // Helper locations.
	bridge BridgeLayout     // Bridge locations.
}

// newTestHost returns a host whose binary was built from testCheckout and
// runs from executable.
func newTestHost(t *testing.T, executable string) *testHost {
	t.Helper()
	files := memoryFiles{}
	destination := filepath.Join(testHome, ".local", "lib", "agent-relay", "crypto-pq-draft-v1", HelperPackageName)
	return &testHost{
		files: files, runner: &recordingRunner{files: files},
		build: fakeBuildInfo{module: "app", root: testCheckout},
		helper: HelperLayout{BinaryName: HelperPackageName, Destination: destination, VersionMarker: destination + ".version",
			Companion: filepath.Join(filepath.Dir(executable), HelperPackageName), Executable: executable},
		bridge: BridgeLayout{Destination: filepath.Join(testHome, ".local", "bin", "agent-relay"), Executable: executable,
			TemporaryDirectory: testTempDir, HelperName: HelperPackageName},
	}
}

// writeCheckout stores a complete Agent Relay checkout at root with the
// given module path.
func (host *testHost) writeCheckout(root, module string) {
	host.files.put(filepath.Join(root, "go.mod"), "// SPDX-License-Identifier: MIT\n\nmodule "+module+"\n")
	host.files.put(filepath.Join(root, "client", "crypto", "Cargo.toml"), "[package]\nname = \"agent-relay-crypto\"\n")
	for _, path := range []string{"client/crypto/build.rs", "client/crypto/Cargo.lock", "client/crypto/src/main.rs",
		"client/storage-key/Cargo.toml", "internal/relay/mcpproxy/proxy.go", "integrations/skills/agent-relay/SKILL.md"} {
		host.files.put(filepath.Join(root, filepath.FromSlash(path)), "content of "+path)
	}
}

// provisioner returns the source policy with the working directory at wd.
func (host *testHost) provisioner(wd string) Provisioner {
	return NewProvisioner(NewSourceLocator(fakeWorkingDirectory(wd), host.files),
		NewCheckoutVerifier(host.files, host.build), host.helperInstaller())
}

// helperInstaller returns the helper installer over the fakes.
func (host *testHost) helperInstaller() HelperInstaller {
	return NewHelperInstaller(host.files, host.files, host.runner, host.helper)
}

// bridgeInstaller returns the bridge installer over the fakes.
func (host *testHost) bridgeInstaller() BridgeInstaller {
	return NewBridgeInstaller(host.files, host.runner, host.bridge)
}

// requireNoBuilds fails when any build command ran.
func (host *testHost) requireNoBuilds(t *testing.T) {
	t.Helper()
	if len(host.runner.calls) != 0 {
		t.Fatalf("build commands ran: %q", host.runner.calls)
	}
}
