// SPDX-License-Identifier: MIT
// Version: 1.0.0

package providersession

import (
	"errors"
	"path/filepath"
	"strconv"
)

// ErrNoClaudeSession means the registry has no live interactive entry for a
// process.
var ErrNoClaudeSession = errors.New("the Claude Code process has no live interactive session entry")

// claudeInteractiveKind is the registry kind of a terminal session.
const claudeInteractiveKind = "interactive"

// SessionOfProcess returns the session the live, interactive Claude Code
// process pid has open, from its own <pid>.json registry entry. A missing,
// malformed, or stale entry (another process now holds the PID), and an
// entry whose kind is not "interactive" (print mode, the SDK), give
// [ErrNoClaudeSession]. A bridge uses it with its parent PID to learn which
// session it serves.
func (probe ClaudeSessionRegistryProbe) SessionOfProcess(pid int) (SessionID, error) {
	if pid <= 0 {
		return "", ErrNoClaudeSession
	}
	entry, err := readClaudeRegistryEntry(filepath.Join(probe.directory, strconv.Itoa(pid)+".json"))
	if err != nil || entry.PID != pid || entry.Kind != claudeInteractiveKind || entry.ProcStart == "" || !probe.liveness.Running(pid, entry.ProcStart) {
		return "", ErrNoClaudeSession
	}
	return ParseSessionID(entry.SessionID)
}
