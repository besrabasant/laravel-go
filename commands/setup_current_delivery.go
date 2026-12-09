// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"fmt"
	"slices"

	"app/internal/relay/enrollclient"
	"app/internal/relay/mcpproxy"
	"app/internal/relay/replydelivery"
	"app/internal/relay/setupwizard"
)

// currentDelivery reads what a connected app has now: its live-session
// peers from its MCP entry joined with its background peers, its work
// peers, and its folder when full background turns are on.
func currentDelivery(installed setupwizard.Installed) (setupwizard.DeliveryPlan, error) {
	entry, err := enrollclient.ReadEntry(installed.Client.Kind)
	if err != nil {
		return setupwizard.DeliveryPlan{}, err
	}
	settings, err := storedDeliverySettings(installed.InstallationID)
	if err != nil {
		return setupwizard.DeliveryPlan{}, err
	}
	plan := setupwizard.DeliveryPlan{Peers: joinedIDs(enrollclient.LiveSessionPeers(entry.Args), settings.BackgroundPeers), WorkPeers: joinedIDs(nil, settings.WorkPeers)}
	if settings.BackgroundMode == replydelivery.BackgroundModeFull {
		plan.Directory = string(settings.BackgroundDirectory)
	}
	return plan, nil
}

// storedDeliverySettings reads the installation's delivery settings file.
func storedDeliverySettings(installationID string) (mcpproxy.DeliverySettings, error) {
	store, err := mcpproxy.OpenDeliverySettingsFile(installationID)
	if err != nil {
		return mcpproxy.DeliverySettings{}, err
	}
	settings, err := store.Current()
	if err != nil {
		return mcpproxy.DeliverySettings{}, fmt.Errorf("its delivery settings cannot be read (%w)", err)
	}
	return settings, nil
}

// joinedIDs is ids followed by the peers it lacks, as agent IDs.
func joinedIDs(ids []int64, peers replydelivery.PeerAllowlist) []int64 {
	joined := append([]int64(nil), ids...)
	for _, peer := range peers {
		if id := int64(peer); !slices.Contains(joined, id) {
			joined = append(joined, id)
		}
	}
	return joined
}
