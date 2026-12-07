// SPDX-License-Identifier: MIT
// Version: 1.0.0

package helperinstall

import (
	"context"
	"fmt"
	"path/filepath"
)

// BridgeInstaller places the MCP bridge executable and its companion helper.
type BridgeInstaller struct {
	store  ExecutableStore // Places files.
	runner CommandRunner   // Runs go build for checkout builds.
	layout BridgeLayout    // File locations.
}

// NewBridgeInstaller returns an installer over the given ports and layout.
func NewBridgeInstaller(store ExecutableStore, runner CommandRunner, layout BridgeLayout) BridgeInstaller {
	return BridgeInstaller{store: store, runner: runner, layout: layout}
}

// Install places the bridge, then copies helperPath beside it.
//
// A persistent running executable (a release binary) is copied. Otherwise
// the bridge is built from checkout when one is verified; with no verified
// checkout the installed bridge is kept, and a temporary `go run` build is
// refused because copying it would leave a binary that is deleted on exit.
func (installer BridgeInstaller) Install(ctx context.Context, helperPath string, checkout *VerifiedCheckout) (string, error) {
	if err := installer.placeBridge(ctx, checkout); err != nil {
		return "", err
	}
	if err := installer.store.InstallExecutable(helperPath, installer.layout.CompanionDestination()); err != nil {
		return "", err
	}
	return installer.layout.Destination, nil
}

// placeBridge chooses between copying, building, and keeping the bridge.
func (installer BridgeInstaller) placeBridge(ctx context.Context, checkout *VerifiedCheckout) error {
	switch {
	case installer.layout.executableIsPersistent():
		return installer.store.InstallExecutable(installer.layout.Executable, installer.layout.Destination)
	case checkout != nil:
		return installer.build(ctx, *checkout)
	case installer.layout.executableIsInstalled():
		return nil
	default:
		return fmt.Errorf("this is a temporary `go run` build and no verified Agent Relay checkout was found to build the bridge from")
	}
}

// build runs go build in the checkout and installs the output.
func (installer BridgeInstaller) build(ctx context.Context, checkout VerifiedCheckout) error {
	output, err := installer.store.ReserveTemporaryPath(filepath.Dir(installer.layout.Destination))
	if err != nil {
		return fmt.Errorf("create temporary bridge path: %w", err)
	}
	defer installer.store.Remove(output)
	if err := installer.runner.Run(ctx, checkout.Root(), "go", "build", "-trimpath", "-o", output, "."); err != nil {
		return fmt.Errorf("build Agent Relay bridge: %w", err)
	}
	return installer.store.InstallExecutable(output, installer.layout.Destination)
}
