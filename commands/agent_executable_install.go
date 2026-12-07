// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"

	"app/internal/relay/helperinstall"
	"app/internal/relay/helperinstall/hostinstall"
)

// agentExecutables are the installed helper and bridge for a user-run
// install, plus any notice the user should see about the helper's source.
type agentExecutables struct {
	helperPath string // Installed MLS helper.
	bridgePath string // Installed MCP bridge.
	notice     string // Why a checkout was not built from; empty otherwise.
}

// releasedCryptoHelper returns the helper for bridge start: the companion
// beside the running executable, else the installed one. It never builds
// and ignores the working directory.
func releasedCryptoHelper() (string, error) {
	layout, err := hostinstall.HelperLayoutForHost()
	if err != nil {
		return "", err
	}
	installer := helperinstall.NewHelperInstaller(hostinstall.OSFiles{}, hostinstall.OSFiles{}, hostinstall.ExecRunner{}, layout)
	installed, err := installer.InstallReleased()
	return installed.Path, err
}

// installAgentExecutables installs the helper and bridge for enrollment and
// crypto refresh. explicitSource is the --source flag value; when empty the
// working directory is used only if it is the checkout this binary was
// built from.
func installAgentExecutables(ctx context.Context, explicitSource string) (agentExecutables, error) {
	provisioner, err := hostProvisioner()
	if err != nil {
		return agentExecutables{}, err
	}
	provisioned, err := provisioner.ProvisionHelper(ctx, explicitSource)
	if err != nil {
		return agentExecutables{}, err
	}
	bridgePath, err := installAgentBridge(ctx, provisioned)
	return agentExecutables{helperPath: provisioned.Helper.Path, bridgePath: bridgePath, notice: provisioned.Notice}, err
}

// hostProvisioner wires the source policy to the host adapters.
func hostProvisioner() (helperinstall.Provisioner, error) {
	layout, err := hostinstall.HelperLayoutForHost()
	if err != nil {
		return helperinstall.Provisioner{}, err
	}
	files := hostinstall.OSFiles{}
	locator := helperinstall.NewSourceLocator(hostinstall.OSWorkingDirectory{}, files)
	verifier := helperinstall.NewCheckoutVerifier(files, hostinstall.RuntimeBuildInfo{})
	installer := helperinstall.NewHelperInstaller(files, files, hostinstall.ExecRunner{}, layout)
	return helperinstall.NewProvisioner(locator, verifier, installer), nil
}

// installAgentBridge places the bridge beside the provisioned helper.
func installAgentBridge(ctx context.Context, provisioned helperinstall.Provisioning) (string, error) {
	layout, err := hostinstall.BridgeLayoutForHost()
	if err != nil {
		return "", err
	}
	installer := helperinstall.NewBridgeInstaller(hostinstall.OSFiles{}, hostinstall.ExecRunner{}, layout)
	return installer.Install(ctx, provisioned.Helper.Path, provisioned.Checkout)
}
