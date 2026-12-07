// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import "slices"

// developmentChannelsFlag is the Claude Code flag that makes it read channel
// notifications from an MCP server.
const developmentChannelsFlag = "--dangerously-load-development-channels"

// ClaudeLaunch is what a Claude process's command line says about pushes:
// whether it reads channel notifications, and whether it can run tools
// without asking the user.
type ClaudeLaunch struct {
	// DevelopmentChannels is true when the process reads channel
	// notifications; without it a push is never seen.
	DevelopmentChannels bool
	// SkipsApprovals is true when the process was started so that it runs
	// tools without the user's approval, or may switch to that mode.
	SkipsApprovals bool
	// PrintMode is true for a one-shot -p/--print process, which is never
	// the user's open session.
	PrintMode bool
}

// ClaudeLaunchCheck reads how the Claude process with the given PID was
// started. Adapter: [ProcClaudeLaunchCheck].
type ClaudeLaunchCheck interface {
	Launch(pid int) (ClaudeLaunch, error)
}

// ProcClaudeLaunchCheck is the operating-system [ClaudeLaunchCheck]; it is
// exact on Linux and permissive elsewhere.
type ProcClaudeLaunchCheck struct{}

// parseClaudeLaunch reads the flags that matter from a command line. The
// bypass flags are --dangerously-skip-permissions,
// --allow-dangerously-skip-permissions (the session may enter bypass mode at
// any time), and --permission-mode bypassPermissions in either spelling.
//
// Example: ["claude", "--dangerously-load-development-channels",
// "--permission-mode=bypassPermissions"] gives both fields true.
func parseClaudeLaunch(arguments []string) ClaudeLaunch {
	launch := ClaudeLaunch{}
	for index, argument := range arguments {
		launch.DevelopmentChannels = launch.DevelopmentChannels || isFlag(argument, developmentChannelsFlag)
		launch.SkipsApprovals = launch.SkipsApprovals || skipsApprovals(arguments, index)
		launch.PrintMode = launch.PrintMode || argument == "-p" || isFlag(argument, "--print")
	}
	return launch
}

// skipsApprovals reports whether the argument at index turns approvals off.
func skipsApprovals(arguments []string, index int) bool {
	argument := arguments[index]
	if isFlag(argument, "--dangerously-skip-permissions") || isFlag(argument, "--allow-dangerously-skip-permissions") {
		return true
	}
	if argument == "--permission-mode=bypassPermissions" {
		return true
	}
	return argument == "--permission-mode" && slices.Equal(arguments[index+1:min(index+2, len(arguments))], []string{"bypassPermissions"})
}

// isFlag reports whether argument is the flag itself or the flag with a
// value attached.
func isFlag(argument, flag string) bool {
	return argument == flag || len(argument) > len(flag) && argument[:len(flag)+1] == flag+"="
}
