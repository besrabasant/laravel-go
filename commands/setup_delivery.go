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

// windowHooks installs a client's hooks that keep its window watching for
// messages; clients without one need nothing more.
var windowHooks = map[relay.AgentClient]func(executable string) error{
	relay.ClientClaude:      enrollclient.InstallClaudeSessionHook,
	relay.ClientAntigravity: enrollclient.InstallAntigravityHooks,
}

// localDelivery (adapter) turns on delivery in the local configuration:
// live-session options on the client's MCP entry, the client's own
// session hooks, and the per-installation delivery settings file.
type localDelivery struct {
	installer *localInstaller
}

// OpenWindow offers messages from peers to the open window first; with no
// peers it removes the live-session options an earlier run set.
func (delivery localDelivery) OpenWindow(ctx context.Context, installed setupwizard.Installed, peers []int64) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	executables, err := delivery.installer.ensureExecutables(ctx)
	if err != nil {
		return err
	}
	if err := enrollclient.SetLiveSessionOptions(installed.Client.Kind, executables.bridgePath, liveSessionOptionsFor(peers)); err != nil {
		return err
	}
	if install, ok := windowHooks[installed.Client.Kind]; ok && len(peers) > 0 {
		return install(executables.bridgePath)
	}
	return nil
}

// Save replaces the settings setup owns (background mode, folder,
// background peers and work peers) in one write, keeping the unprotected
// Codex pushes the person allowed with relay:agent:delivery:configure.
func (localDelivery) Save(installed setupwizard.Installed, plan setupwizard.DeliveryPlan) error {
	store, err := mcpproxy.OpenDeliverySettingsFile(installed.InstallationID)
	if err != nil {
		return err
	}
	current, err := store.Current()
	if err != nil {
		return err
	}
	settings, err := plannedDeliverySettings(plan, current)
	if err != nil {
		return err
	}
	return store.Save(settings)
}

// plannedDeliverySettings builds the settings of the plan.
func plannedDeliverySettings(plan setupwizard.DeliveryPlan, current mcpproxy.DeliverySettings) (mcpproxy.DeliverySettings, error) {
	builder := mcpproxy.NewDeliverySettingsBuilder().AssignWorkFrom(peerIDs(plan.WorkPeers)...).At(time.Now())
	if plan.Directory != "" {
		builder.Background(replydelivery.BackgroundModeFull).InDirectory(plan.Directory).ForBackgroundPeers(peerIDs(plan.Peers)...)
	}
	if current.AllowUnprotectedLive {
		builder.AllowUnprotectedLive(current.UnprotectedLivePeers...)
	}
	return builder.Build()
}

// liveSessionOptionsFor is the live-session options for peers; none
// without peers, which turns open-window delivery off.
func liveSessionOptionsFor(peers []int64) []string {
	if len(peers) == 0 {
		return nil
	}
	return enrollclient.LiveSessionArguments(peers)
}

// peerIDs converts agent IDs to delivery peers.
func peerIDs(ids []int64) []replydelivery.PeerID {
	peers := make([]replydelivery.PeerID, len(ids))
	for index, id := range ids {
		peers[index] = replydelivery.PeerID(id)
	}
	return peers
}
