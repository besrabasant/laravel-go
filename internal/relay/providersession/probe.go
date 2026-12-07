// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Package providersession detects whether a provider CLI thread is already
// open in another process, using only markers the provider itself maintains.
// It never modifies, deletes, or creates those markers.
//
// Supported markers:
//
//   - Antigravity: an exclusive flock on
//     ~/.gemini/antigravity-cli/presence/<conversation>.lock, held by every
//     agy process with that conversation open.
//   - Claude Code (Linux): the live-session registry
//     ~/.claude/sessions/<pid>.json (or $CLAUDE_CONFIG_DIR/sessions), whose
//     entries name the open session and the owning process's start time.
//
// Codex has no comparable marker: ~/.codex/thread-writer-locks/<thread>.lock
// is held by the Codex app-server for every thread it has loaded, whether or
// not a window shows it, and `codex exec` turns were not observed taking it,
// so treating it as "open" would stall relay delivery indefinitely.
package providersession

import "app/internal/relay"

// OpenSessionProbe reports whether a provider thread is open in a process
// other than the caller. Implementations fail open: a missing marker means
// "not open", and only unexpected I/O errors are returned.
type OpenSessionProbe interface {
	SessionOpen(id SessionID) (bool, error)
}

// ProbeForClient returns the probe for a provider, or nil when the provider
// exposes no reliable open-session marker or its marker location cannot be
// resolved (for example, no home directory).
//
// Example:
//
//	if probe := providersession.ProbeForClient(relay.ClientAntigravity); probe != nil {
//		open, err := probe.SessionOpen(id)
//	}
func ProbeForClient(client relay.AgentClient) OpenSessionProbe {
	switch client {
	case relay.ClientAntigravity:
		return antigravityProbeForUser()
	case relay.ClientClaude:
		return claudeProbeForUser()
	default:
		return nil
	}
}
