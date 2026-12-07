// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"errors"
	"path/filepath"
	"regexp"
)

// codexThreadPattern accepts the identifier forms Codex uses for threads:
// ASCII letters, digits, '-' and '_', at most 128 characters.
var codexThreadPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// CodexThreadID is a Codex app-server thread the user registered for live
// pushes. Only a parsed value is representable.
type CodexThreadID string

// ParseCodexThreadID accepts a Codex thread ID such as the UUID shown by
// `codex resume`; anything else is rejected.
//
// Example:
//
//	thread, err := livesession.ParseCodexThreadID("019a5c1e-7a6b-7c2d-9e0f-112233445566")
func ParseCodexThreadID(raw string) (CodexThreadID, error) {
	if !codexThreadPattern.MatchString(raw) {
		return "", errors.New("Codex thread ID must contain only letters, digits, '-' and '_'")
	}
	return CodexThreadID(raw), nil
}

// CodexTarget is where a Codex push goes: a thread on the app-server daemon
// listening at an owner-only Unix socket. Both come from the user's
// registration; neither is guessed.
type CodexTarget struct {
	// Thread is the registered thread that receives the turn.
	Thread CodexThreadID
	// SocketPath is the absolute path of the daemon's control socket, for
	// example the app-server-control socket under $CODEX_HOME.
	SocketPath string
}

// Valid reports whether the target names a thread and an absolute, clean
// socket path.
func (target CodexTarget) Valid() bool {
	return target.Thread != "" && filepath.IsAbs(target.SocketPath) && filepath.Clean(target.SocketPath) == target.SocketPath
}
