// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

// developmentChannelsFlag is the Claude Code flag that makes it read channel
// notifications from an MCP server.
const developmentChannelsFlag = "--dangerously-load-development-channels"

// ClaudeLaunchCheck reports whether the Claude process with the given PID
// was started so that it reads channel notifications. Adapter:
// [ProcClaudeLaunchCheck].
type ClaudeLaunchCheck interface {
	DevelopmentChannelsEnabled(pid int) (bool, error)
}

// ProcClaudeLaunchCheck is the operating-system [ClaudeLaunchCheck]; it is
// exact on Linux and permissive elsewhere.
type ProcClaudeLaunchCheck struct{}
