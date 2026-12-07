// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build !linux

package livesession

// DevelopmentChannelsEnabled cannot read another process's arguments
// portably outside Linux, so it reports true. A Claude session started
// without the flag then drops the push silently, and the message falls back
// to a background turn after the claim timeout.
func (ProcClaudeLaunchCheck) DevelopmentChannelsEnabled(int) (bool, error) {
	return true, nil
}
