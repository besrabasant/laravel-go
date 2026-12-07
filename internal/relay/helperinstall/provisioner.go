// SPDX-License-Identifier: MIT
// Version: 1.0.0

package helperinstall

import (
	"context"
	"errors"
	"fmt"
)

// BuildHint tells the user how to build the helper from source.
const BuildHint = "to build from source, run the command from the Agent Relay checkout with `go run .`, or pass --source=<checkout>"

// Provisioning is the result of a user-run install.
type Provisioning struct {
	Helper   HelperInstallation // Installed helper.
	Checkout *VerifiedCheckout  // Verified build source, or nil.
	Notice   string             // Why a found checkout was not used; empty otherwise.
}

// Provisioner implements the source policy for user-run commands
// (enrollment and crypto refresh). Bridge start uses
// [HelperInstaller.InstallReleased] directly and never reaches this type.
type Provisioner struct {
	locator  SourceLocator    // Finds the candidate checkout.
	verifier CheckoutVerifier // Accepts or rejects it.
	helper   HelperInstaller  // Builds or places the helper.
}

// NewProvisioner composes the source policy.
func NewProvisioner(locator SourceLocator, verifier CheckoutVerifier, helper HelperInstaller) Provisioner {
	return Provisioner{locator: locator, verifier: verifier, helper: helper}
}

// ProvisionHelper builds the helper from a verified checkout, or falls back
// to the released helper.
//
// An explicit --source that fails verification is an error. A
// working-directory module that fails verification is not built from; the
// released helper is used and Notice explains why. With no released helper
// either, the error carries both reasons and [BuildHint].
func (provisioner Provisioner) ProvisionHelper(ctx context.Context, explicitSource string) (Provisioning, error) {
	candidate, found, err := provisioner.locator.Locate(explicitSource)
	if err != nil {
		return Provisioning{}, err
	}
	if !found {
		return provisioner.released(nil)
	}
	checkout, err := provisioner.verifier.Verify(candidate)
	if err != nil {
		return provisioner.rejected(candidate, err)
	}
	installed, err := provisioner.helper.BuildFromCheckout(ctx, checkout)
	return Provisioning{Helper: installed, Checkout: &checkout}, err
}

// rejected handles a candidate that failed verification: an explicit
// --source is an error, a working-directory module falls back.
func (provisioner Provisioner) rejected(candidate SourceCandidate, reason error) (Provisioning, error) {
	if candidate.Origin == OriginExplicitFlag {
		return Provisioning{}, reason
	}
	return provisioner.released(reason)
}

// released installs the released helper; skipped is why a found checkout
// was not built from.
func (provisioner Provisioner) released(skipped error) (Provisioning, error) {
	installed, err := provisioner.helper.InstallReleased()
	if err != nil {
		return Provisioning{}, releasedFailure(err, skipped)
	}
	result := Provisioning{Helper: installed}
	if skipped != nil {
		result.Notice = fmt.Sprintf("Not building the MLS helper from source: %v. Using the %s helper; %s.", skipped, sourceLabel(installed.Source), BuildHint)
	}
	return result, nil
}

// releasedFailure joins the fallback error with the skipped-checkout reason.
func releasedFailure(err, skipped error) error {
	if skipped == nil {
		return fmt.Errorf("%w; %s", err, BuildHint)
	}
	return errors.Join(fmt.Errorf("%w; %s", err, BuildHint), skipped)
}

// sourceLabel names a released helper source for the notice.
func sourceLabel(source HelperSource) string {
	if source == HelperFromCompanion {
		return "packaged"
	}
	return "installed"
}
