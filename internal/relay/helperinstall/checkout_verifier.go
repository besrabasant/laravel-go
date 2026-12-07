// SPDX-License-Identifier: MIT
// Version: 1.0.0

package helperinstall

import (
	"bufio"
	"bytes"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// HelperPackageName is the Cargo package that builds the MLS helper.
const HelperPackageName = "agent-relay-crypto"

// checkoutMarkers are paths every Agent Relay checkout contains. They make
// an accidental match with an unrelated Go module unlikely; they are not a
// defence against a crafted copy, which the origin check covers.
var checkoutMarkers = []string{
	"client/crypto/Cargo.lock",
	"client/crypto/src",
	"client/storage-key/Cargo.toml",
	"internal/relay/mcpproxy",
	"integrations/skills/agent-relay/SKILL.md",
}

// VerifiedCheckout is a checkout the verifier accepted as a build source.
// Only [CheckoutVerifier.Verify] creates one with a root.
type VerifiedCheckout struct {
	root string // Resolved absolute checkout directory.
}

// Root returns the verified checkout directory.
func (checkout VerifiedCheckout) Root() string { return checkout.root }

// CheckoutVerifier decides whether a candidate may be built from.
//
// A candidate passes when all of these hold:
//   - working-directory candidates resolve to the checkout this binary was
//     compiled from ([BuildInfo.SourceCheckoutRoot]); an explicit --source
//     path is the user's own choice and skips this check;
//   - its go.mod module path equals this binary's main module path;
//   - client/crypto/Cargo.toml declares package [HelperPackageName];
//   - every checkout marker exists.
//
// The content checks only reject wrong directories; anyone can copy them.
// The origin check is what stops a repository the user merely has open from
// supplying the helper.
type CheckoutVerifier struct {
	files CheckoutReader // Reads the candidate.
	build BuildInfo      // Describes the running binary.
}

// NewCheckoutVerifier returns a verifier over the given ports.
func NewCheckoutVerifier(files CheckoutReader, build BuildInfo) CheckoutVerifier {
	return CheckoutVerifier{files: files, build: build}
}

// Verify returns the candidate as a [VerifiedCheckout], or an error naming
// the first check it failed.
func (verifier CheckoutVerifier) Verify(candidate SourceCandidate) (VerifiedCheckout, error) {
	root, err := verifier.files.ResolvePath(candidate.Root)
	if err != nil {
		return VerifiedCheckout{}, fmt.Errorf("resolve %s: %w", candidate.Root, err)
	}
	checks := []func(string) error{verifier.checkModulePath, verifier.checkHelperPackage, verifier.checkMarkers}
	if candidate.Origin == OriginWorkingDirectory {
		checks = append([]func(string) error{verifier.checkBuiltFrom}, checks...)
	}
	for _, check := range checks {
		if err := check(root); err != nil {
			return VerifiedCheckout{}, fmt.Errorf("%s is not a verified Agent Relay checkout: %w", root, err)
		}
	}
	return VerifiedCheckout{root: root}, nil
}

// checkBuiltFrom requires root to be the checkout this binary came from.
func (verifier CheckoutVerifier) checkBuiltFrom(root string) error {
	built, known := verifier.build.SourceCheckoutRoot()
	if !known {
		return fmt.Errorf("this binary does not record its source checkout")
	}
	resolved, err := verifier.files.ResolvePath(built)
	if err != nil || !samePath(resolved, root) {
		return fmt.Errorf("it is not the checkout this binary was built from")
	}
	return nil
}

// checkModulePath compares go.mod's module path with the running binary's.
func (verifier CheckoutVerifier) checkModulePath(root string) error {
	content, err := verifier.files.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return fmt.Errorf("read go.mod: %w", err)
	}
	want := verifier.build.MainModulePath()
	if got := goModulePath(content); want == "" || got != want {
		return fmt.Errorf("go.mod module %q does not match this binary's module %q", got, want)
	}
	return nil
}

// checkHelperPackage requires the helper crate's package name.
func (verifier CheckoutVerifier) checkHelperPackage(root string) error {
	content, err := verifier.files.ReadFile(filepath.Join(root, "client", "crypto", "Cargo.toml"))
	if err != nil {
		return fmt.Errorf("read client/crypto/Cargo.toml: %w", err)
	}
	var manifest struct {
		Package struct {
			Name string `toml:"name"`
		} `toml:"package"`
	}
	if err := toml.Unmarshal(cargoPackageTable(content), &manifest); err != nil || manifest.Package.Name != HelperPackageName {
		return fmt.Errorf("client/crypto/Cargo.toml does not declare package %s", HelperPackageName)
	}
	return nil
}

// checkMarkers requires every checkout marker to exist.
func (verifier CheckoutVerifier) checkMarkers(root string) error {
	for _, marker := range checkoutMarkers {
		present, err := verifier.files.Exists(filepath.Join(root, filepath.FromSlash(marker)))
		if err != nil || !present {
			return fmt.Errorf("missing %s", marker)
		}
	}
	return nil
}

// cargoPackageTable returns the [package] table of a Cargo manifest. Only
// that table is parsed, because the rest of the manifest may use TOML 1.1
// syntax (multi-line inline tables) that the TOML library rejects.
func cargoPackageTable(content []byte) []byte {
	var table bytes.Buffer
	inPackage := false
	for _, line := range strings.SplitAfter(string(content), "\n") {
		if header := strings.TrimSpace(line); strings.HasPrefix(header, "[") {
			inPackage = header == "[package]"
		}
		if inPackage {
			table.WriteString(line)
		}
	}
	return table.Bytes()
}

// goModulePath returns the module directive's path, or "" when absent.
func goModulePath(content []byte) string {
	scanner := bufio.NewScanner(bytes.NewReader(content))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) >= 2 && fields[0] == "module" {
			return strings.Trim(fields[1], "\"`")
		}
	}
	return ""
}
