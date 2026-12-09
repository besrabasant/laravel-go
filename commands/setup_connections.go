// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"app/internal/relay"
	"app/internal/relay/enrollclient"
	"app/internal/relay/mcpproxy"
	"app/internal/relay/setupwizard"
)

// errTokenMissing explains an app whose token is not stored.
var errTokenMissing = errors.New("its token is not in the OS credential store")

// localConnections (adapter) sorts the chosen apps: not set up for this
// relay here (no registered installation, or an entry for another relay),
// connected (a stored token the relay answers who_am_i with), or set up
// for this relay but not checkable.
type localConnections struct{}

// Connected returns the connected apps under their relay names and the
// apps that could not be checked, with the reason.
func (localConnections) Connected(ctx context.Context, relayURL string, clients []setupwizard.Client) (setupwizard.Found, error) {
	var found setupwizard.Found
	for _, client := range clients {
		connection, setUp, err := lookUpConnection(ctx, relayURL, client)
		switch {
		case !setUp:
		case err != nil:
			found.Unchecked = append(found.Unchecked, setupwizard.Unchecked{Client: client, Reason: err.Error()})
		default:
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
		return setupwizard.Connection{}, errTokenMissing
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
