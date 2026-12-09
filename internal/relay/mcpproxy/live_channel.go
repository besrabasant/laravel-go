// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"fmt"
	"slices"

	"app/internal/relay"
)

// LiveChannel names one way a relay message reaches the user's open
// session. The values are stored in the live-session registration, so they
// are stable wire strings.
type LiveChannel string

const (
	// LiveChannelClaude pushes the full text as a Claude Code channel
	// notification into the registered Claude session.
	LiveChannelClaude LiveChannel = "claude-channel"
	// LiveChannelCodex starts or steers a turn on the registered Codex
	// thread through the app-server daemon (experimental).
	LiveChannelCodex LiveChannel = "codex-app-server"
	// LiveChannelDesktop shows a desktop notification with metadata only.
	LiveChannelDesktop LiveChannel = "desktop"
	// LiveChannelWatch appends a metadata line to the installation's offer
	// file, which the registered Claude session follows with its own
	// background monitor; it needs no development channel.
	LiveChannelWatch LiveChannel = "watch-file"
)

// ParseLiveChannel accepts a known channel name.
//
// Example:
//
//	channel, err := mcpproxy.ParseLiveChannel("desktop")
func ParseLiveChannel(raw string) (LiveChannel, error) {
	channel := LiveChannel(raw)
	if !slices.Contains([]LiveChannel{LiveChannelClaude, LiveChannelCodex, LiveChannelDesktop, LiveChannelWatch}, channel) {
		return "", fmt.Errorf("unknown live channel %q; use %s, %s, %s, or %s", raw, LiveChannelClaude, LiveChannelCodex, LiveChannelWatch, LiveChannelDesktop)
	}
	return channel, nil
}

// liveChannelsFor lists the channels a provider supports: its own push, if
// it has one, the offer file for Claude and Antigravity, and the desktop
// notification. Antigravity has no supported push, so its default is the
// desktop notification.
func liveChannelsFor(provider relay.AgentClient) []LiveChannel {
	switch provider {
	case relay.ClientClaude:
		return []LiveChannel{LiveChannelClaude, LiveChannelWatch, LiveChannelDesktop}
	case relay.ClientCodex:
		return []LiveChannel{LiveChannelCodex, LiveChannelDesktop}
	}
	return []LiveChannel{LiveChannelDesktop, LiveChannelWatch}
}

// defaultLiveChannels is the provider's own push, or desktop for Antigravity.
func defaultLiveChannels(provider relay.AgentClient) []LiveChannel {
	return liveChannelsFor(provider)[:1]
}

// supportedLiveChannels reports whether the list is not empty, names each
// channel at most once (a repeated desktop channel would notify twice), and
// holds only channels available for the provider.
func supportedLiveChannels(provider relay.AgentClient, channels []LiveChannel) bool {
	supported := liveChannelsFor(provider)
	return len(channels) > 0 && !hasDuplicateChannel(channels) && !slices.ContainsFunc(channels, func(channel LiveChannel) bool {
		return !slices.Contains(supported, channel)
	})
}

// hasDuplicateChannel reports whether any channel appears twice.
func hasDuplicateChannel(channels []LiveChannel) bool {
	unique := slices.Clone(channels)
	slices.Sort(unique)
	return len(slices.Compact(unique)) != len(channels)
}

// isClaudeSessionChannel reports whether the channel targets a Claude
// session by its session ID when the provider is Claude.
func isClaudeSessionChannel(channel LiveChannel) bool {
	return channel == LiveChannelClaude || channel == LiveChannelWatch
}
