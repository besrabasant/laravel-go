// SPDX-License-Identifier: MIT
// Version: 1.0.0

package setupwizard

import (
	"context"
	"slices"
)

// configuredApps are the chosen apps sorted by what one run does with
// them: kept because already connected, enrolled now, or skipped because
// they are set up for this relay but could not be checked.
type configuredApps struct {
	kept     []Connection
	enrolled []Installed
	skipped  []Unchecked
}

// all is every app the run configures, kept ones first.
func (apps configuredApps) all() []Installed {
	all := make([]Installed, 0, len(apps.kept)+len(apps.enrolled))
	for _, one := range apps.kept {
		all = append(all, one.Installed)
	}
	return append(all, apps.enrolled...)
}

// toEnroll is the clients neither kept nor skipped.
func (apps configuredApps) toEnroll(clients []Client) []Client {
	return slices.DeleteFunc(slices.Clone(clients), func(client Client) bool {
		kept := slices.ContainsFunc(apps.kept, func(one Connection) bool { return one.Client.Kind == client.Kind })
		return kept || slices.ContainsFunc(apps.skipped, func(one Unchecked) bool { return one.Client.Kind == client.Kind })
	})
}

// connect keeps the connected apps, skips the ones that could not be
// checked, and enrolls the rest under one code; with nothing to enroll no
// code is shown. An app ticked for reconnecting is enrolled either way.
func (wizard *Wizard) connect(ctx context.Context, relayURL string, clients []Client) (configuredApps, error) {
	found, err := wizard.connections.Connected(ctx, relayURL, clients)
	if err != nil {
		return configuredApps{}, err
	}
	again, err := wizard.askReconnect(ctx, found)
	if err != nil {
		return configuredApps{}, err
	}
	apps := configuredApps{kept: notTicked(found.Connected, again, Connection.client), skipped: notTicked(found.Unchecked, again, Unchecked.client)}
	apps.enrolled, err = wizard.enrollNew(ctx, relayURL, apps.toEnroll(clients))
	return apps, err
}

// askReconnect asks only when some app is set up for this relay.
func (wizard *Wizard) askReconnect(ctx context.Context, found Found) ([]Client, error) {
	if found.Empty() {
		return nil, nil
	}
	return wizard.prompt.Reconnect(ctx, found)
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

// client is the connected app's client.
func (connection Connection) client() Client { return connection.Client }

// client is the unchecked app's client.
func (unchecked Unchecked) client() Client { return unchecked.Client }

// notTicked keeps the apps whose client was not ticked in again.
func notTicked[App any](apps []App, again []Client, clientOf func(App) Client) []App {
	return slices.DeleteFunc(slices.Clone(apps), func(app App) bool {
		return slices.ContainsFunc(again, func(one Client) bool { return one.Kind == clientOf(app).Kind })
	})
}
