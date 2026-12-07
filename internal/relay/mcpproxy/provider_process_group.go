// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"os/exec"
	"time"
)

// providerTerminationGrace is how long a provider turn's process group gets
// to exit after SIGTERM before it is killed with SIGKILL. It is also the
// [exec.Cmd.WaitDelay], so Wait never blocks longer than this after the
// group was told to stop.
const providerTerminationGrace = 3 * time.Second

// providerProcessGroup owns the lifetime of one provider turn and every
// process it starts, such as the provider's own Agent Relay MCP bridge and
// helper processes. On Unix the turn runs in its own process group so the
// whole tree can be stopped together; see provider_process_group_unix.go.
//
// Example:
//
//	command := exec.CommandContext(ctx, "codex", arguments...)
//	group := newProviderProcessGroup(command)
//	defer group.Close()
type providerProcessGroup struct {
	command *exec.Cmd
}

// newProviderProcessGroup configures an unstarted command so that context
// cancellation or the turn's time limit stops its whole process group, and
// returns the group for cleanup after the turn ends.
func newProviderProcessGroup(command *exec.Cmd) providerProcessGroup {
	applyProviderGroupAttributes(command)
	command.WaitDelay = providerTerminationGrace
	return providerProcessGroup{command: command}
}

// Close stops group members that outlived the provider process, for example
// a grandchild that ignored its parent's exit. It is a no-op when the
// command never started or the group is already empty.
func (group providerProcessGroup) Close() {
	if group.command.Process != nil {
		stopProviderGroupMembers(group.command)
	}
}
