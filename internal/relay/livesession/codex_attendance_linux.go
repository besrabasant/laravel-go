// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build linux

package livesession

import (
	"os"
	"path/filepath"
	"strings"
)

// Attended scans the process table for a Codex terminal client of the
// current user in directory. Processes that vanish or cannot be read are
// skipped.
func (attendance ProcCodexAttendance) Attended(directory string) (bool, error) {
	entries, err := os.ReadDir(attendance.root)
	if err != nil {
		return false, err
	}
	directory = filepath.Clean(directory)
	for _, entry := range entries {
		if attendance.terminalClientIn(entry.Name(), directory) {
			return true, nil
		}
	}
	return false, nil
}

// terminalClientIn checks one process: owner, command line, a terminal on
// stdin, and its working directory.
func (attendance ProcCodexAttendance) terminalClientIn(pid, directory string) bool {
	process := filepath.Join(attendance.root, pid)
	info, err := os.Stat(process)
	if err != nil || !info.IsDir() || !ownedByCurrentUser(info) {
		return false
	}
	cmdline, err := os.ReadFile(filepath.Join(process, "cmdline"))
	if err != nil || !isCodexTerminalClient(strings.Split(strings.TrimSuffix(string(cmdline), "\x00"), "\x00")) {
		return false
	}
	stdin, _ := os.Readlink(filepath.Join(process, "fd", "0"))
	cwd, _ := os.Readlink(filepath.Join(process, "cwd"))
	return isTerminalDevice(stdin) && filepath.Clean(cwd) == directory
}

// isTerminalDevice reports whether a stdin link names a terminal.
func isTerminalDevice(path string) bool {
	return strings.HasPrefix(path, "/dev/pts/") || strings.HasPrefix(path, "/dev/tty")
}
