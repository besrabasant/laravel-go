// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import "app/internal/relay/replydelivery"

// workAssigners (port) answers whether the user trusts a sender to assign
// work to this agent. Adapter: [DeliverySettingsFile].
type workAssigners interface {
	AssignsWork(sender replydelivery.PeerID) bool
}

// noWorkAssigners trusts no sender; it stands in when the settings cannot
// be opened, so a push falls back to the cautious notice.
type noWorkAssigners struct{}

// AssignsWork always refuses.
func (noWorkAssigners) AssignsWork(replydelivery.PeerID) bool { return false }

// installationWorkAssigners opens the installation's delivery settings, or
// trusts no sender when they cannot be opened.
func installationWorkAssigners(installationID string) workAssigners {
	store, err := OpenDeliverySettingsFile(installationID)
	if err != nil {
		return noWorkAssigners{}
	}
	return store
}
