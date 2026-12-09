// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"strings"

	"app/internal/relay"
	"app/internal/relay/enrollclient"
	"app/internal/relay/mcpproxy"
	"app/internal/relay/setupwizard"
)

// localConnections (adapter) finds the chosen apps already connected to a
// relay on this machine: registered installation, an agent-relay entry for
// the same relay, a stored token, and a who_am_i the relay answers with it.
type localConnections struct{}

// Connected returns each connected app under the name it has on the relay.
func (localConnections) Connected(ctx context.Context, relayURL string, clients []setupwizard.Client) ([]setupwizard.Installed, error) {
	connected := make([]setupwizard.Installed, 0, len(clients))
	for _, client := range clients {
		if one, ok := existingConnection(ctx, relayURL, client); ok {
			connected = append(connected, one)
		}
	}
	return connected, nil
}

// existingConnection is the client's connection to relayURL, if it has one.
func existingConnection(ctx context.Context, relayURL string, client setupwizard.Client) (setupwizard.Installed, bool) {
	installationID, err := enrollclient.InstallationIDForClient(client.Kind)
	if err != nil || !entryUsesRelay(client.Kind, relayURL) {
		return setupwizard.Installed{}, false
	}
	token, err := enrollclient.LoadToken(enrollclient.SystemCredentialStore{}, installationID)
	if err != nil {
		return setupwizard.Installed{}, false
	}
	self, err := agentOfToken(ctx, relayURL, token)
	if err != nil {
		return setupwizard.Installed{}, false
	}
	client.Name = self.Name
	return setupwizard.Installed{Enrolled: setupwizard.Enrolled{Client: client, AgentID: self.ID, Token: token}, InstallationID: installationID}, true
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
