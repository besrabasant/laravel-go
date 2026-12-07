// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build !linux

package livesession

// NewProcCodexAttendance returns an attendance that never finds a window.
func NewProcCodexAttendance() ProcCodexAttendance {
	return ProcCodexAttendance{}
}

// Clients never finds a Codex window outside Linux, where the relay cannot
// read other processes' working directories, terminals and sockets, so
// Codex pushes fall back to background turns there.
func (ProcCodexAttendance) Clients(string, string) (int, error) {
	return 0, nil
}
