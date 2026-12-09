// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"time"

	"app/internal/relay/replydelivery"
)

// DeliverySettingsBuilder assembles [DeliverySettings] step by step (builder
// pattern) and validates them once in Build, after resolving the directory.
//
// Example:
//
//	settings, err := mcpproxy.NewDeliverySettingsBuilder().
//		Background(replydelivery.BackgroundModeFull).
//		InDirectory("/home/me/project").
//		ForBackgroundPeers(12).
//		AllowUnprotectedLive(12).
//		Build()
type DeliverySettingsBuilder struct {
	settings  DeliverySettings
	directory string // Unresolved directory, resolved in Build.
}

// NewDeliverySettingsBuilder starts from [DefaultDeliverySettings].
func NewDeliverySettingsBuilder() *DeliverySettingsBuilder {
	return &DeliverySettingsBuilder{settings: DefaultDeliverySettings()}
}

// Background selects the background mode.
func (builder *DeliverySettingsBuilder) Background(mode replydelivery.BackgroundMode) *DeliverySettingsBuilder {
	builder.settings.BackgroundMode = mode
	return builder
}

// InDirectory sets the absolute directory full turns run in.
func (builder *DeliverySettingsBuilder) InDirectory(directory string) *DeliverySettingsBuilder {
	builder.directory = directory
	return builder
}

// ForBackgroundPeers adds senders that may start full turns.
func (builder *DeliverySettingsBuilder) ForBackgroundPeers(peers ...replydelivery.PeerID) *DeliverySettingsBuilder {
	builder.settings.BackgroundPeers = append(builder.settings.BackgroundPeers, peers...)
	return builder
}

// AllowUnprotectedLive enables pushes into a Codex session without approvals
// for exactly these senders; with no peers Build fails.
func (builder *DeliverySettingsBuilder) AllowUnprotectedLive(peers ...replydelivery.PeerID) *DeliverySettingsBuilder {
	builder.settings.AllowUnprotectedLive = true
	builder.settings.UnprotectedLivePeers = append(builder.settings.UnprotectedLivePeers, peers...)
	return builder
}

// AssignWorkFrom names senders the user trusts to assign work to this agent.
func (builder *DeliverySettingsBuilder) AssignWorkFrom(peers ...replydelivery.PeerID) *DeliverySettingsBuilder {
	builder.settings.WorkPeers = append(builder.settings.WorkPeers, peers...)
	return builder
}

// At records when the settings were configured.
func (builder *DeliverySettingsBuilder) At(configuredAt time.Time) *DeliverySettingsBuilder {
	builder.settings.ConfiguredAt = configuredAt.UTC()
	return builder
}

// Build resolves the directory's symlinks and validates the settings.
func (builder *DeliverySettingsBuilder) Build() (DeliverySettings, error) {
	settings := builder.settings
	if builder.directory != "" {
		resolved, err := resolveWorkingDirectory(builder.directory)
		if err != nil {
			return DeliverySettings{}, err
		}
		settings.BackgroundDirectory = replydelivery.AgentWorkingDirectory(resolved)
	}
	return settings, settings.validate()
}
