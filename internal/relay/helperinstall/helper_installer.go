// SPDX-License-Identifier: MIT
// Version: 1.0.0

package helperinstall

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// ErrNoReleasedHelper means neither a packaged companion nor an installed
// helper exists.
var ErrNoReleasedHelper = errors.New("no MLS helper is packaged beside the relay executable or installed")

// HelperSource records where the installed helper came from.
type HelperSource int

const (
	// HelperFromCompanion is the helper packaged beside the running executable.
	HelperFromCompanion HelperSource = iota + 1
	// HelperFromInstalled is the helper already at the destination.
	HelperFromInstalled
	// HelperFromCheckout is a helper built from a verified checkout.
	HelperFromCheckout
)

// HelperInstallation is the result of placing the helper.
type HelperInstallation struct {
	Path   string       // Installed helper the bridge runs.
	Source HelperSource // Where it came from.
}

// HelperInstaller places the MLS helper at its destination.
type HelperInstaller struct {
	store  ExecutableStore // Places files.
	files  CheckoutReader  // Reads checkout sources for the version hash.
	runner CommandRunner   // Runs cargo for checkout builds.
	layout HelperLayout    // File locations.
}

// NewHelperInstaller returns an installer over the given ports and layout.
func NewHelperInstaller(store ExecutableStore, files CheckoutReader, runner CommandRunner, layout HelperLayout) HelperInstaller {
	return HelperInstaller{store: store, files: files, runner: runner, layout: layout}
}

// InstallReleased installs the companion helper when one is packaged beside
// the running executable, else keeps the installed helper. It never builds
// and never looks at the working directory, so bridge start is unaffected
// by whatever repository the MCP client runs in.
func (installer HelperInstaller) InstallReleased() (HelperInstallation, error) {
	layout := installer.layout
	if !samePath(layout.Executable, layout.Destination) {
		installed, ok, err := installer.installCompanion()
		if ok || err != nil {
			return installed, err
		}
	}
	present, err := installer.store.Exists(layout.Destination)
	if err != nil {
		return HelperInstallation{}, fmt.Errorf("inspect installed MLS helper: %w", err)
	}
	if !present {
		return HelperInstallation{}, ErrNoReleasedHelper
	}
	return HelperInstallation{Path: layout.Destination, Source: HelperFromInstalled}, nil
}

// installCompanion copies a packaged companion over the destination. ok is
// false when no companion exists.
func (installer HelperInstaller) installCompanion() (installed HelperInstallation, ok bool, err error) {
	layout := installer.layout
	present, err := installer.store.Exists(layout.Companion)
	if err != nil || !present {
		return HelperInstallation{}, false, wrapError("inspect packaged MLS helper", err)
	}
	installed = HelperInstallation{Path: layout.Destination, Source: HelperFromCompanion}
	if installer.store.SameContent(layout.Companion, layout.Destination) {
		return installed, true, nil
	}
	if err := installer.store.InstallExecutable(layout.Companion, layout.Destination); err != nil {
		return HelperInstallation{}, false, err
	}
	_ = installer.store.Remove(layout.VersionMarker)
	return installed, true, nil
}

// BuildFromCheckout builds the helper with cargo in a verified checkout and
// installs it, unless the installed helper already has the same source
// version.
func (installer HelperInstaller) BuildFromCheckout(ctx context.Context, checkout VerifiedCheckout) (HelperInstallation, error) {
	version, err := helperSourceVersion(installer.files, checkout)
	if err != nil {
		return HelperInstallation{}, err
	}
	installed := HelperInstallation{Path: installer.layout.Destination, Source: HelperFromCheckout}
	if current, err := installer.isCurrent(version); current || err != nil {
		return installed, err
	}
	if err := installer.build(ctx, checkout); err != nil {
		return HelperInstallation{}, err
	}
	if err := installer.store.WriteFileAtomic(installer.layout.VersionMarker, []byte(string(version)+"\n")); err != nil {
		return HelperInstallation{}, fmt.Errorf("record installed MLS helper version: %w", err)
	}
	return installed, nil
}

// isCurrent reports whether the installed helper was built from version.
func (installer HelperInstaller) isCurrent(version SourceVersion) (bool, error) {
	marker, err := installer.store.ReadFile(installer.layout.VersionMarker)
	if err != nil || strings.TrimSpace(string(marker)) != string(version) {
		return false, nil
	}
	present, err := installer.store.Exists(installer.layout.Destination)
	return present, wrapError("inspect installed MLS helper", err)
}

// build runs cargo for the helper binary and installs the result.
func (installer HelperInstaller) build(ctx context.Context, checkout VerifiedCheckout) error {
	crateRoot := filepath.Join(checkout.Root(), "client", "crypto")
	err := installer.runner.Run(ctx, checkout.Root(), "cargo", "build", "--locked", "--release",
		"--manifest-path", filepath.Join(crateRoot, "Cargo.toml"), "--bin", HelperPackageName)
	if err != nil {
		return fmt.Errorf("build MLS crypto helper: %w", err)
	}
	built := filepath.Join(crateRoot, "target", "release", installer.layout.BinaryName)
	return installer.store.InstallExecutable(built, installer.layout.Destination)
}

// wrapError adds context to err and keeps nil as nil.
func wrapError(action string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", action, err)
}
