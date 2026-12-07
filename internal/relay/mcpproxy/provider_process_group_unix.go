// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build unix

package mcpproxy

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// applyProviderGroupAttributes starts the provider as the leader of a new
// process group and replaces the default cancellation, which kills only the
// direct child, with a group-wide SIGTERM followed by SIGKILL.
func applyProviderGroupAttributes(command *exec.Cmd) {
	attributes := &syscall.SysProcAttr{Setpgid: true}
	setProviderParentDeathSignal(attributes)
	command.SysProcAttr = attributes
	command.Cancel = func() error { return terminateProviderGroup(command.Process.Pid) }
}

// stopProviderGroupMembers terminates whatever is left in a finished turn's
// group. An empty group is not an error.
func stopProviderGroupMembers(command *exec.Cmd) {
	_ = terminateProviderGroup(command.Process.Pid)
}

// terminateProviderGroup sends SIGTERM to the process group led by leader
// and schedules SIGKILL after [providerTerminationGrace]. The group ID is
// the leader's PID; the kernel does not reuse that number while any member
// is alive, and an empty group returns [os.ErrProcessDone] so no kill is
// scheduled. Agent CLIs have been seen ignoring SIGTERM and SIGHUP, so the
// SIGKILL is never skipped while members remain.
func terminateProviderGroup(leader int) error {
	err := syscall.Kill(-leader, syscall.SIGTERM)
	if errors.Is(err, syscall.ESRCH) {
		return os.ErrProcessDone
	}
	if err != nil {
		return err
	}
	time.AfterFunc(providerTerminationGrace, func() { _ = syscall.Kill(-leader, syscall.SIGKILL) })
	return nil
}
