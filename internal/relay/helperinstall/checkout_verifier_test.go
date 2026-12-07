// SPDX-License-Identifier: MIT
// Version: 1.0.0

package helperinstall

import (
	"path/filepath"
	"strings"
	"testing"
)

// verifierCase breaks one verification rule of a valid checkout.
type verifierCase struct {
	change func(host *testHost) // Breaks one rule; nil keeps the checkout valid.
	want   string               // Expected error fragment; "" means verified.
}

// verifierCases covers each rule for a working-directory candidate.
var verifierCases = map[string]verifierCase{
	"genuine checkout": {},
	"other checkout":   {func(host *testHost) { host.build.root = testUntrusted }, "not the checkout this binary was built from"},
	"trimpath binary":  {func(host *testHost) { host.build.root = "" }, "does not record its source checkout"},
	"other module":     {func(host *testHost) { host.build.module = "example.com/relay" }, "does not match"},
	"other crate": {func(host *testHost) {
		host.files.put(filepath.Join(testCheckout, "client", "crypto", "Cargo.toml"), "[package]\nname = \"evil\"\n")
	}, "does not declare package"},
	"missing marker": {func(host *testHost) {
		_ = host.files.Remove(filepath.Join(testCheckout, "client", "storage-key", "Cargo.toml"))
	}, "missing client/storage-key/Cargo.toml"},
}

// TestCheckoutVerifierNamesTheFailedCheck runs every verifierCases entry.
func TestCheckoutVerifierNamesTheFailedCheck(t *testing.T) {
	for name, test := range verifierCases {
		t.Run(name, func(t *testing.T) {
			host := newTestHost(t, goRunExecutable)
			host.writeCheckout(testCheckout, "app")
			if test.change != nil {
				test.change(host)
			}
			_, err := NewCheckoutVerifier(host.files, host.build).Verify(SourceCandidate{Root: testCheckout, Origin: OriginWorkingDirectory})
			requireErrorContaining(t, err, test.want)
		})
	}
}

// requireErrorContaining fails unless err is nil for an empty want, or
// contains want otherwise.
func requireErrorContaining(t *testing.T, err error, want string) {
	t.Helper()
	if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
		t.Fatalf("err = %v, want %q", err, want)
	}
}

// TestCargoPackageTableSkipsOtherTables checks that a multi-line inline
// table outside [package] does not stop the package name being read.
func TestCargoPackageTableSkipsOtherTables(t *testing.T) {
	manifest := "# header\n[package]\nname = \"agent-relay-crypto\"\n\n[dependencies]\nopenmls = {\n    version = \"=0.9.2\",\n}\n"
	if got := string(cargoPackageTable([]byte(manifest))); got != "[package]\nname = \"agent-relay-crypto\"\n\n" {
		t.Fatalf("table = %q", got)
	}
}
