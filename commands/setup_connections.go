// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"fmt"
	"strings"

	"app/internal/relay"
	"app/internal/relay/enrollclient"
	"app/internal/relay/mcpproxy"
	"app/internal/relay/setupwizard"
)

// localConnections (adapter) finds the chosen apps connected to a relay on
// this machine: a registered installation, an entry for the same relay, a
// stored token the relay answers who_am_i with, and readable settings.
type localConnections struct{}

// Connected returns the connected apps under their relay names.
func (localConnections) Connected(ctx context.Context, relayURL string, clients []setupwizard.Client) (setupwizard.Found, error) {
	var found setupwizard.Found
	for _, client := range clients {
		if connection, setUp, err := lookUpConnection(ctx, relayURL, client); setUp && err == nil {
			found.Connected = append(found.Connected, connection)
		}
	}
	return found, nil
}

// lookUpConnection reports whether the client is set up for relayURL here
// and, if so, its checked connection or why it could not be checked.
func lookUpConnection(ctx context.Context, relayURL string, client setupwizard.Client) (setupwizard.Connection, bool, error) {
	installationID, err := enrollclient.InstallationIDForClient(client.Kind)
	if err != nil || !entryUsesRelay(client.Kind, relayURL) {
		return setupwizard.Connection{}, false, nil
	}
	connection, err := checkedConnection(ctx, relayURL, client, installationID)
	return connection, true, err
}

// checkedConnection proves the stored token with who_am_i and reads the
// app's current delivery.
func checkedConnection(ctx context.Context, relayURL string, client setupwizard.Client, installationID string) (setupwizard.Connection, error) {
	token, err := enrollclient.LoadToken(enrollclient.SystemCredentialStore{}, installationID)
	if err != nil {
		return setupwizard.Connection{}, err
	}
	self, err := agentOfToken(ctx, relayURL, token)
	if err != nil {
		return setupwizard.Connection{}, fmt.Errorf("the relay did not answer who_am_i with its token (%w)", err)
	}
	client.Name = self.Name
	installed := setupwizard.Installed{Enrolled: setupwizard.Enrolled{Client: client, AgentID: self.ID, Token: token}, InstallationID: installationID}
	current, err := currentDelivery(installed)
	return setupwizard.Connection{Installed: installed, Current: current}, err
}

// entryUsesRelay reports whether the client's agent-relay entry points at relayURL.
func entryUsesRelay(client relay.AgentClient, relayURL string) bool {
	entry, err := enrollclient.ReadEntry(client)
	return err == nil && strings.TrimRight(urlArgument(entry.Args), "/") == strings.TrimRight(relayURL, "/")
}

// agentOfToken asks the relay which agent the token belongs to.
func agentOfToken(ctx context.Context, relayURL, token string) (relay.Agent, error) {
	ctx, cancel := context.WithTimeout(ctx, doctorProbeTimeout)
	defer cancel()
	var self relay.Agent
	remote, err := mcpproxy.ConnectRemote(ctx, relayURL, token)
	if err != nil {
		return self, err
	}
	defer remote.Close()
	err = callStructured(ctx, remote, "who_am_i", &self)
	return self, err
}
