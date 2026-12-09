// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"app/internal/relay/replydelivery"
)

// deliverySettingsRecord is the on-disk form of [DeliverySettings].
//
// Example:
//
//	{"background_mode":"full","background_directory":"/home/me/project",
//	 "background_peers":[12],"allow_unprotected_live":true,
//	 "unprotected_live_peers":[12],"configured_at":"2026-12-08T10:00:00Z"}
type deliverySettingsRecord struct {
	BackgroundMode       replydelivery.BackgroundMode `json:"background_mode"`
	BackgroundDirectory  string                       `json:"background_directory,omitempty"`
	BackgroundPeers      replydelivery.PeerAllowlist  `json:"background_peers,omitempty"`
	AllowUnprotectedLive bool                         `json:"allow_unprotected_live"`
	UnprotectedLivePeers replydelivery.PeerAllowlist  `json:"unprotected_live_peers,omitempty"`
	WorkPeers            replydelivery.PeerAllowlist  `json:"work_peers,omitempty"`
	ConfiguredAt         time.Time                    `json:"configured_at"`
}

// DeliverySettingsFile stores one installation's [DeliverySettings] in the
// owner-only <installation-id>.delivery.json beside the watcher lock.
// Enrollment never writes it, so it survives re-enrollment. It is the
// [replydelivery.BackgroundPolicies] the core reads on every attempt and the
// unprotected-push policy the Codex adapter reads on every offer.
type DeliverySettingsFile struct {
	path string
}

// OpenDeliverySettingsFile returns the settings file of an installation and
// creates its owner-only watcher directory.
func OpenDeliverySettingsFile(installationID string) (DeliverySettingsFile, error) {
	files, err := prepareAutonomousWatcherFiles(installationID)
	return DeliverySettingsFile{path: files.deliverySettingsPath}, err
}

// Save validates and atomically replaces the settings.
func (store DeliverySettingsFile) Save(settings DeliverySettings) error {
	if err := settings.validate(); err != nil {
		return err
	}
	encoded, err := json.Marshal(newDeliverySettingsRecord(settings))
	if err != nil {
		return fmt.Errorf("encode delivery settings: %w", err)
	}
	return writeOwnerOnlyFile(store.path, encoded)
}

// Clear removes the settings, restoring the defaults; clearing absent
// settings is not an error.
func (store DeliverySettingsFile) Clear() error {
	if err := os.Remove(store.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("clear delivery settings: %w", err)
	}
	return nil
}

// Current returns the stored settings, or the defaults when none exist. A
// file that is not owner-only, unreadable, or invalid is an error.
func (store DeliverySettingsFile) Current() (DeliverySettings, error) {
	err := checkOwnerOnlyFile(store.path)
	if errors.Is(err, os.ErrNotExist) {
		return DefaultDeliverySettings(), nil
	}
	if err != nil {
		return DeliverySettings{}, fmt.Errorf("delivery settings file: %w", err)
	}
	data, err := os.ReadFile(store.path)
	if err != nil {
		return DeliverySettings{}, fmt.Errorf("read delivery settings: %w", err)
	}
	return decodeDeliverySettings(data)
}

// CurrentBackgroundPolicy re-reads the settings and, for full mode,
// re-verifies that the directory still resolves to itself; a missing or
// moved directory wraps [replydelivery.ErrBackgroundDirectoryMissing].
func (store DeliverySettingsFile) CurrentBackgroundPolicy() (replydelivery.BackgroundPolicy, error) {
	settings, err := store.Current()
	if err != nil || settings.BackgroundMode != replydelivery.BackgroundModeFull {
		return settings.backgroundPolicy(), err
	}
	if err := verifyResolvedWorkingDirectory(string(settings.BackgroundDirectory)); err != nil {
		return settings.backgroundPolicy(), fmt.Errorf("%w: %w", replydelivery.ErrBackgroundDirectoryMissing, err)
	}
	return settings.backgroundPolicy(), nil
}

// AllowsUnprotectedPush reports whether sender may push into a session that
// runs without approvals. It fails closed: unreadable settings allow nothing.
func (store DeliverySettingsFile) AllowsUnprotectedPush(sender replydelivery.PeerID) bool {
	settings, err := store.Current()
	if err != nil {
		slog.Warn("read delivery settings; unprotected pushes refused", "error", err)
		return false
	}
	return settings.allowsUnprotectedLive(sender)
}

// AssignsWork reports whether the user trusts sender to assign work to this
// agent. It fails closed: unreadable settings trust no one.
func (store DeliverySettingsFile) AssignsWork(sender replydelivery.PeerID) bool {
	settings, err := store.Current()
	if err != nil {
		slog.Warn("read delivery settings; no peer assigns work", "error", err)
		return false
	}
	return settings.assignsWork(sender)
}

// newDeliverySettingsRecord converts settings to their stored form.
func newDeliverySettingsRecord(settings DeliverySettings) deliverySettingsRecord {
	return deliverySettingsRecord{
		BackgroundMode: settings.BackgroundMode, BackgroundDirectory: string(settings.BackgroundDirectory),
		BackgroundPeers: settings.BackgroundPeers, AllowUnprotectedLive: settings.AllowUnprotectedLive,
		UnprotectedLivePeers: settings.UnprotectedLivePeers, WorkPeers: settings.WorkPeers,
		ConfiguredAt: settings.ConfiguredAt.UTC(),
	}
}

// decodeDeliverySettings parses and validates a stored record, so a
// tampered file cannot enable a feature without naming its peers.
func decodeDeliverySettings(data []byte) (DeliverySettings, error) {
	var record deliverySettingsRecord
	if err := json.Unmarshal(data, &record); err != nil {
		return DeliverySettings{}, fmt.Errorf("decode delivery settings: %w", err)
	}
	settings := DeliverySettings{
		BackgroundMode: record.BackgroundMode, BackgroundDirectory: replydelivery.AgentWorkingDirectory(record.BackgroundDirectory),
		BackgroundPeers: record.BackgroundPeers, AllowUnprotectedLive: record.AllowUnprotectedLive,
		UnprotectedLivePeers: record.UnprotectedLivePeers, WorkPeers: record.WorkPeers,
		ConfiguredAt: record.ConfiguredAt,
	}
	return settings, settings.validate()
}
