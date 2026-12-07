// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build !linux

package livesession

// Attended never finds a Codex window outside Linux, where the relay cannot
// read other processes' working directories and terminals, so Codex pushes
// fall back to background turns there.
func (ProcCodexAttendance) Attended(string) (bool, error) {
	return false, nil
}
