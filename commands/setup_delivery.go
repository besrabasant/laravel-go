// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"runtime"
	"time"

	"app/internal/relay"
	"app/internal/relay/enrollclient"
	"app/internal/relay/mcpproxy"
	"app/internal/relay/replydelivery"
	"app/internal/relay/setupwizard"
)

// localDelivery (adapter) turns on delivery in the local configuration:
// live-session options on the client's MCP entry, the client's own
// session hook, and the per-installation delivery settings file.
type localDelivery struct {
	installer *localInstaller
}

// windowHooks installs a client's hook that keeps its window watching for
// messages; clients without one need nothing more.
var windowHooks = map[relay.AgentClient]func(executable string) error{
	relay.ClientClaude: enrollclient.InstallClaudeSessionHook,
}

// OpenWindow offers messages from peers to the open window first.
func (delivery localDelivery) OpenWindow(_ context.Context, installed setupwizard.Installed, peers []int64) error {
	if runtime.GOOS == "windows" || len(peers) == 0 {
		return nil
	}
	bridge := delivery.installer.executables.bridgePath
	if err := enrollclient.SetLiveSessionOptions(installed.Client.Kind, bridge, enrollclient.LiveSessionArguments(peers)); err != nil {
		return err
	}
	if install, ok := windowHooks[installed.Client.Kind]; ok {
		return install(bridge)
	}
	return nil
}

// FullTurns lets peers start full background turns in directory.
func (localDelivery) FullTurns(installed setupwizard.Installed, directory string, peers []int64) error {
	store, err := mcpproxy.OpenDeliverySettingsFile(installed.InstallationID)
	if err != nil {
		return err
	}
	settings, err := mcpproxy.NewDeliverySettingsBuilder().Background(replydelivery.BackgroundModeFull).InDirectory(directory).
		ForBackgroundPeers(peerIDs(peers)...).At(time.Now()).Build()
	if err != nil {
		return err
	}
	return store.Save(settings)
}

// peerIDs converts agent IDs to delivery peers.
func peerIDs(ids []int64) []replydelivery.PeerID {
	peers := make([]replydelivery.PeerID, len(ids))
	for index, id := range ids {
		peers[index] = replydelivery.PeerID(id)
	}
	return peers
}
