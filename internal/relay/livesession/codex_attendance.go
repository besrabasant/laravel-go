// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"path/filepath"
	"slices"
)

// CodexAttendance reports whether a user-facing Codex client has a working
// directory open. The app-server keeps a thread loaded, and runs turns on
// it, after its window closes, and exposes no list of attached clients, so
// this is the check that a person is there to see a push. Adapter:
// [ProcCodexAttendance].
type CodexAttendance interface {
	Attended(directory string) (bool, error)
}

// ProcCodexAttendance is the operating-system [CodexAttendance]: on Linux a
// Codex terminal client (not app-server, exec, or an MCP server) of the
// current user, with a terminal on stdin and the directory as its working
// directory, must be running. Elsewhere it never finds one.
type ProcCodexAttendance struct {
	root string
}

// NewProcCodexAttendance reads the live process table.
func NewProcCodexAttendance() ProcCodexAttendance {
	return ProcCodexAttendance{root: "/proc"}
}

// codexHeadlessSubcommands start Codex without a window the user watches.
var codexHeadlessSubcommands = []string{"app-server", "exec", "e", "mcp", "mcp-server", "proto"}

// isCodexTerminalClient reports whether a command line runs the Codex
// terminal UI: the native codex binary or a Node launcher of it, with no
// headless subcommand anywhere in its arguments.
//
// Example: ["codex", "resume"] is one; ["codex", "app-server", "--listen", "unix://"] is not.
func isCodexTerminalClient(arguments []string) bool {
	if len(arguments) > 1 && filepath.Base(arguments[0]) == "node" {
		arguments = arguments[1:]
	}
	if len(arguments) == 0 || filepath.Base(arguments[0]) != "codex" {
		return false
	}
	return !slices.ContainsFunc(arguments[1:], func(argument string) bool {
		return slices.Contains(codexHeadlessSubcommands, argument)
	})
}
