// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build !linux

package livesession

// Launch cannot read another process's arguments portably outside Linux, so
// it reports channels enabled and approvals on. A Claude session started
// without channels then drops the push silently and the message falls back
// after the claim timeout; a session started without approvals is not
// detected there.
func (ProcClaudeLaunchCheck) Launch(int) (ClaudeLaunch, error) {
	return ClaudeLaunch{DevelopmentChannels: true}, nil
}
