// SPDX-License-Identifier: MIT
// Version: 1.0.0

package setupwizard

import (
	"context"
	"slices"
)

// configuredApps are the apps one run configures: those it kept because
// they were already connected, and those it enrolled now.
type configuredApps struct {
	kept, enrolled []Installed
}

// all is every configured app, kept ones first.
func (apps configuredApps) all() []Installed {
	return append(slices.Clone(apps.kept), apps.enrolled...)
}

// connect keeps the chosen apps already connected to this relay and
// enrolls the rest under one code; with nothing to enroll no code is shown.
func (wizard *Wizard) connect(ctx context.Context, relayURL string, clients []Client) (configuredApps, error) {
	kept, err := wizard.keptConnections(ctx, relayURL, clients)
	if err != nil {
		return configuredApps{}, err
	}
	enrolled, err := wizard.enrollNew(ctx, relayURL, withoutKept(clients, kept))
	return configuredApps{kept: kept, enrolled: enrolled}, err
}

// keptConnections are the connected apps the person did not pick to
// reconnect as new agents; the question is asked only when one exists.
func (wizard *Wizard) keptConnections(ctx context.Context, relayURL string, clients []Client) ([]Installed, error) {
	connected, err := wizard.connections.Connected(ctx, relayURL, clients)
	if err != nil || len(connected) == 0 {
		return nil, err
	}
	again, err := wizard.prompt.Reconnect(ctx, connected)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(connected, func(one Installed) bool { return containsKind(again, one.Client) }), nil
}

// enrollNew enrolls clients under one code and installs each one.
func (wizard *Wizard) enrollNew(ctx context.Context, relayURL string, clients []Client) ([]Installed, error) {
	if len(clients) == 0 {
		return nil, nil
	}
	enrolled, err := wizard.enroll.Enroll(ctx, relayURL, clients, wizard.showCode(ctx, relayURL))
	if err != nil {
		return nil, err
	}
	return wizard.installAll(ctx, relayURL, enrolled)
}

// installAll configures each enrolled client.
func (wizard *Wizard) installAll(ctx context.Context, relayURL string, enrolled []Enrolled) ([]Installed, error) {
	installed := make([]Installed, 0, len(enrolled))
	for _, one := range enrolled {
		done, err := wizard.install.Install(ctx, relayURL, one)
		if err != nil {
			return installed, err
		}
		installed = append(installed, done)
	}
	return installed, nil
}

// withoutKept is the clients that still need enrolling.
func withoutKept(clients []Client, kept []Installed) []Client {
	return slices.DeleteFunc(slices.Clone(clients), func(client Client) bool {
		return slices.ContainsFunc(kept, func(one Installed) bool { return one.Client.Kind == client.Kind })
	})
}

// containsKind reports whether clients holds a client of the same kind.
func containsKind(clients []Client, client Client) bool {
	return slices.ContainsFunc(clients, func(one Client) bool { return one.Kind == client.Kind })
}
