// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"

	"go.laravel.com/console"

	"app/internal/relay/enrollclient"
	"app/internal/relay/setupwizard"
)

// localInstaller (adapter) installs the bridge and MLS helper once, then
// stores each client's token in the OS credential store, writes its MCP
// entry and skill, and creates its MLS identity.
type localInstaller struct {
	c           *console.Console
	source      string
	executables *agentExecutables
}

// Install configures one enrolled client.
func (installer *localInstaller) Install(ctx context.Context, relayURL string, enrolled setupwizard.Enrolled) (setupwizard.Installed, error) {
	runtime, err := installer.runtimeFor(ctx, relayURL, enrolled)
	if err != nil {
		return setupwizard.Installed{}, err
	}
	created, err := enrollclient.NewInstallationID()
	if err != nil {
		return setupwizard.Installed{}, err
	}
	if err := configureApprovedEnrollment(ctx, installer.c, runtime, enrolled.Token, created); err != nil {
		return setupwizard.Installed{}, err
	}
	installationID, err := enrollclient.InstallationIDForClient(enrolled.Client.Kind)
	return setupwizard.Installed{Enrolled: enrolled, InstallationID: installationID}, err
}

// runtimeFor is the enrollment runtime of one client.
func (installer *localInstaller) runtimeFor(ctx context.Context, relayURL string, enrolled setupwizard.Enrolled) (enrollmentRuntime, error) {
	executables, err := installer.ensureExecutables(ctx)
	if err != nil {
		return enrollmentRuntime{}, err
	}
	return enrollmentRuntime{name: enrolled.Client.Name, client: enrolled.Client.Kind, baseURL: relayURL,
		helperPath: executables.helperPath, bridgePath: executables.bridgePath, allowDraftMLS: true}, nil
}

// ensureExecutables installs the bridge and helper on first use.
func (installer *localInstaller) ensureExecutables(ctx context.Context) (agentExecutables, error) {
	if installer.executables != nil {
		return *installer.executables, nil
	}
	executables, err := installAgentExecutables(ctx, installer.source)
	if err != nil {
		return agentExecutables{}, err
	}
	showSourceNotice(installer.c, executables.notice)
	installer.executables = &executables
	return executables, nil
}
