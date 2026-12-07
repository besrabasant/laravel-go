// SPDX-License-Identifier: MIT
// Version: 1.0.0

package hostinstall

import (
	"testing"

	"app/internal/relay/helperinstall"
)

// moduleBuildInfo is the build information of a binary compiled from this
// checkout as module "app", the main module of `go run .` here.
type moduleBuildInfo struct{ RuntimeBuildInfo }

// MainModulePath returns the checkout's module path; a test binary records
// none of its own.
func (moduleBuildInfo) MainModulePath() string { return "app" }

// TestThisCheckoutPassesVerification keeps the verifier's markers in step
// with the repository: the checkout these tests run in must verify.
func TestThisCheckoutPassesVerification(t *testing.T) {
	root, ok := RuntimeBuildInfo{}.SourceCheckoutRoot()
	if !ok {
		t.Fatal("no source checkout recorded")
	}
	verifier := helperinstall.NewCheckoutVerifier(OSFiles{}, moduleBuildInfo{})
	candidate := helperinstall.SourceCandidate{Root: root, Origin: helperinstall.OriginWorkingDirectory}
	if _, err := verifier.Verify(candidate); err != nil {
		t.Fatal(err)
	}
}
