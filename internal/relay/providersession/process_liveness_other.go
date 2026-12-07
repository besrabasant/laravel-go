// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build !linux

package providersession

// systemProcessLiveness cannot match Claude Code's recorded start time
// outside Linux, so every registry entry is treated as stale and the Claude
// probe reports "not open" there.
type systemProcessLiveness struct{}

// Running always reports false on this platform.
func (systemProcessLiveness) Running(int, string) bool {
	return false
}
