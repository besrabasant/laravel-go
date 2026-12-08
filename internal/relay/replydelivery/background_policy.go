// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import (
	"errors"
	"fmt"
)

// BackgroundMode selects what a background reply turn may do. The values are
// persisted in the user's delivery settings file, so they are stable wire
// strings; unknown values are rejected by [ParseBackgroundMode].
type BackgroundMode string

const (
	// BackgroundModeRelayOnly runs today's background turn: a fresh (or
	// forked) provider turn with the relay tools only. It is the default.
	BackgroundModeRelayOnly BackgroundMode = "relay_only"
	// BackgroundModeFull runs the turn as the full agent, in the agent's
	// working directory with its normal tools and project instructions, for
	// the peers the user named only.
	BackgroundModeFull BackgroundMode = "full"
)

// ParseBackgroundMode validates a mode read from a flag or the settings
// file. An empty value selects [BackgroundModeRelayOnly].
//
// Example: ParseBackgroundMode("full") returns BackgroundModeFull.
func ParseBackgroundMode(raw string) (BackgroundMode, error) {
	mode := BackgroundMode(raw)
	switch mode {
	case "":
		return BackgroundModeRelayOnly, nil
	case BackgroundModeRelayOnly, BackgroundModeFull:
		return mode, nil
	}
	return "", fmt.Errorf("background mode must be %q or %q", BackgroundModeRelayOnly, BackgroundModeFull)
}

// AgentWorkingDirectory is the absolute, symlink-resolved directory a full
// background turn runs in. Adapters resolve and re-verify it; the core only
// passes it on.
type AgentWorkingDirectory string

// ErrBackgroundDirectoryMissing is returned by [BackgroundPolicies] adapters
// when full mode is configured but its directory is gone or moved. The core
// then runs a relay-only turn ([FullFallbackDirectoryMissing]).
var ErrBackgroundDirectoryMissing = errors.New("background working directory is missing")

// BackgroundPolicy is the user's current choice for background turns.
type BackgroundPolicy struct {
	// Mode is relay-only unless the user configured full turns.
	Mode BackgroundMode
	// Directory is where full turns run; set only for [BackgroundModeFull].
	Directory AgentWorkingDirectory
	// FullPeers are the senders whose messages may start a full turn. They
	// are independent of the live-session peers.
	FullPeers PeerAllowlist
}

// DefaultBackgroundPolicy is the policy of an installation with no settings:
// every background turn is relay-only, as before full turns existed.
func DefaultBackgroundPolicy() BackgroundPolicy {
	return BackgroundPolicy{Mode: BackgroundModeRelayOnly}
}

// BackgroundPolicies reads the user's background policy. The core reads it on
// every attempt, so a configure or clear takes effect without a restart. A
// missing settings file is not an error: adapters return
// [DefaultBackgroundPolicy]. Adapter: the owner-only delivery settings file
// written only by the relay:agent:delivery console commands.
type BackgroundPolicies interface {
	CurrentBackgroundPolicy() (BackgroundPolicy, error)
}
