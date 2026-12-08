// SPDX-License-Identifier: MIT
// Version: 1.0.0

package providersession

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"regexp"
)

// maxClaudeRegistryEntry bounds how much of one registry file is read.
const maxClaudeRegistryEntry = 64 * 1024

// claudeRegistryName matches registry entries, which are named <pid>.json.
var claudeRegistryName = regexp.MustCompile(`^[0-9]+\.json$`)

// processLiveness confirms that a PID still belongs to the process that
// wrote a registry entry, so a stale entry or a reused PID is ignored.
type processLiveness interface {
	Running(pid int, startTime string) bool
}

// ClaudeSessionRegistryProbe checks Claude Code's live-session registry.
// Each running Claude Code process writes <pid>.json with its session ID
// and process start time; an entry counts only while that exact process
// runs. The registry is internal to Claude Code, so a format change makes
// the probe report "not open" rather than block delivery.
type ClaudeSessionRegistryProbe struct {
	directory string          // Registry directory.
	liveness  processLiveness // Verifies each entry's owner.
}

// NewClaudeSessionRegistryProbe checks the registry in directory.
func NewClaudeSessionRegistryProbe(directory string) ClaudeSessionRegistryProbe {
	return ClaudeSessionRegistryProbe{directory: directory, liveness: systemProcessLiveness{}}
}

// claudeRegistryEntry holds the only registry fields the probe reads.
type claudeRegistryEntry struct {
	PID       int    `json:"pid"`
	SessionID string `json:"sessionId"`
	ProcStart string `json:"procStart"`
	// Kind is "interactive" for a terminal session; print-mode and SDK
	// processes also write entries.
	Kind string `json:"kind"`
	// Name is the session's name, as /rename sets it; may be empty.
	Name string `json:"name"`
}

// SessionOpen reports whether a live Claude Code process has id open.
func (probe ClaudeSessionRegistryProbe) SessionOpen(id SessionID) (bool, error) {
	pid, err := probe.OwnerPID(id)
	return pid > 0, err
}

// OwnerPID returns the process ID of the live Claude Code process that has
// id open, or 0 when none does. Live-session delivery uses it to find the
// bridge whose stdio parent is the registered session.
func (probe ClaudeSessionRegistryProbe) OwnerPID(id SessionID) (int, error) {
	names, err := os.ReadDir(probe.directory)
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	for _, name := range names {
		if pid := probe.openingPID(name.Name(), id); pid > 0 {
			return pid, nil
		}
	}
	return 0, nil
}

// openingPID returns the owner of one registry file when the file is a
// registry entry naming id for a live owner, and 0 otherwise. Unreadable or
// malformed entries are skipped.
func (probe ClaudeSessionRegistryProbe) openingPID(name string, id SessionID) int {
	if !claudeRegistryName.MatchString(name) {
		return 0
	}
	entry, err := readClaudeRegistryEntry(filepath.Join(probe.directory, name))
	if err != nil || entry.SessionID != string(id) || entry.PID <= 0 || entry.ProcStart == "" {
		return 0
	}
	if !probe.liveness.Running(entry.PID, entry.ProcStart) {
		return 0
	}
	return entry.PID
}

// readClaudeRegistryEntry decodes a bounded prefix of one registry file.
func readClaudeRegistryEntry(path string) (claudeRegistryEntry, error) {
	file, err := os.Open(path)
	if err != nil {
		return claudeRegistryEntry{}, err
	}
	defer file.Close()
	var entry claudeRegistryEntry
	err = json.NewDecoder(io.LimitReader(file, maxClaudeRegistryEntry)).Decode(&entry)
	return entry, err
}

// ClaudeSessionRegistryDirectory returns $CLAUDE_CONFIG_DIR/sessions, or
// ~/.claude/sessions when the variable is unset, matching where the CLI
// that runs relay turns (which inherits this environment) registers.
func ClaudeSessionRegistryDirectory() (string, error) {
	if configured := os.Getenv("CLAUDE_CONFIG_DIR"); configured != "" {
		return filepath.Join(configured, "sessions"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".claude", "sessions"), nil
}

// claudeProbeForUser builds the probe for the current user's registry.
func claudeProbeForUser() OpenSessionProbe {
	directory, err := ClaudeSessionRegistryDirectory()
	if err != nil {
		return nil
	}
	return NewClaudeSessionRegistryProbe(directory)
}

// NameOfProcess returns the name of the session the live Claude Code
// process pid has open, or "" when it has no entry, no name, or the entry
// belongs to an earlier process with the same PID.
func (probe ClaudeSessionRegistryProbe) NameOfProcess(pid int) string {
	if pid <= 0 {
		return ""
	}
	entry, err := readClaudeRegistryEntry(filepath.Join(probe.directory, strconv.Itoa(pid)+".json"))
	if err != nil || entry.PID != pid || !probe.liveness.Running(entry.PID, entry.ProcStart) {
		return ""
	}
	return entry.Name
}
