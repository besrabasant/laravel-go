// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"errors"
	"path/filepath"
	"time"

	"app/internal/relay/replydelivery"
)

// DeliverySettings is the user's open-session-first configuration for one
// installation. The zero-risk default ([DefaultDeliverySettings]) keeps
// relay-only background turns and refuses pushes into Codex sessions that run
// without approvals. Only the relay:agent:delivery console commands write it;
// no MCP tool can, so a model cannot widen its own reach.
type DeliverySettings struct {
	// BackgroundMode selects relay-only or full background turns.
	BackgroundMode replydelivery.BackgroundMode
	// BackgroundDirectory is the resolved directory full turns run in.
	BackgroundDirectory replydelivery.AgentWorkingDirectory
	// BackgroundPeers may start full turns; independent of live-session peers.
	BackgroundPeers replydelivery.PeerAllowlist
	// AllowUnprotectedLive lets the listed peers push into a Codex session
	// that runs without approvals. Off by default.
	AllowUnprotectedLive bool
	// UnprotectedLivePeers are the only senders such pushes accept.
	UnprotectedLivePeers replydelivery.PeerAllowlist
	// WorkPeers are senders the user trusts to assign work: a live push of
	// their message asks the session to carry the request out within the
	// user's rules instead of only answering it. Empty by default.
	WorkPeers replydelivery.PeerAllowlist
	// ConfiguredAt is when the user last configured the settings.
	ConfiguredAt time.Time
}

// DefaultDeliverySettings is what an installation without a settings file uses.
func DefaultDeliverySettings() DeliverySettings {
	return DeliverySettings{BackgroundMode: replydelivery.BackgroundModeRelayOnly}
}

// validate enforces that each opt-in names its peers and that nothing is
// set for a feature that is off, so a stale peer list can never re-enable it.
func (settings DeliverySettings) validate() error {
	if _, err := replydelivery.ParseBackgroundMode(string(settings.BackgroundMode)); err != nil {
		return err
	}
	if err := settings.validateBackground(); err != nil {
		return err
	}
	return settings.validateUnprotectedLive()
}

// validateBackground checks the full-turn fields.
func (settings DeliverySettings) validateBackground() error {
	full := settings.BackgroundMode == replydelivery.BackgroundModeFull
	switch {
	case !full && (settings.BackgroundDirectory != "" || len(settings.BackgroundPeers) > 0):
		return errors.New("a background directory and peers are only used with --background-mode=full")
	case !full:
		return nil
	case !filepath.IsAbs(string(settings.BackgroundDirectory)):
		return errors.New("full background turns need an absolute --background-directory")
	case !settings.BackgroundPeers.Valid():
		return errors.New("full background turns need at least one --background-peer")
	}
	return nil
}

// validateUnprotectedLive checks the unprotected-push fields.
func (settings DeliverySettings) validateUnprotectedLive() error {
	switch {
	case !settings.AllowUnprotectedLive && len(settings.UnprotectedLivePeers) > 0:
		return errors.New("--unprotected-live-peer needs --allow-unprotected-live")
	case settings.AllowUnprotectedLive && !settings.UnprotectedLivePeers.Valid():
		return errors.New("--allow-unprotected-live needs at least one --unprotected-live-peer")
	}
	return nil
}

// backgroundPolicy maps the settings to the core's policy.
func (settings DeliverySettings) backgroundPolicy() replydelivery.BackgroundPolicy {
	return replydelivery.BackgroundPolicy{
		Mode: settings.BackgroundMode, Directory: settings.BackgroundDirectory, FullPeers: settings.BackgroundPeers,
	}
}

// assignsWork reports whether the user trusts sender to assign work.
func (settings DeliverySettings) assignsWork(sender replydelivery.PeerID) bool {
	return settings.WorkPeers.Contains(sender)
}

// allowsUnprotectedLive reports whether sender may push into a session that
// runs without approvals.
func (settings DeliverySettings) allowsUnprotectedLive(sender replydelivery.PeerID) bool {
	return settings.AllowUnprotectedLive && settings.UnprotectedLivePeers.Contains(sender)
}
