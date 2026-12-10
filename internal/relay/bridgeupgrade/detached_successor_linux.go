// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build linux

package bridgeupgrade

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

// DetachedSuccessor is the fallback [ImageReplacer] for when execve(2) is
// refused. It starts Path (with Args, Args[0] included) as an independent
// process in its own session, handing it this process's standard streams
// and every descriptor not marked close-on-exec, the resume handoff
// included, exactly as an exec would. The successor then serves the agent
// directly; no pipe runs through this process. This process only waits
// for it and exits with its status, so killing this process, or its
// process group, leaves the successor running; it ends when the agent
// closes its input.
type DetachedSuccessor struct {
	Path string
	Args []string
	// Exit ends this process with the successor's status; nil means
	// os.Exit. Tests replace it.
	Exit func(code int)
}

// Replace starts the successor and never returns once it has started;
// it returns an error only when the successor could not be started.
func (successor DetachedSuccessor) Replace(environment []string) error {
	command := successor.command(environment)
	if err := command.Start(); err != nil {
		return fmt.Errorf("start %s as this bridge's successor: %w", successor.Path, err)
	}
	successor.exit(exitCode(command.Wait()))
	return nil
}

// command describes the successor: the same streams, its own session.
func (successor DetachedSuccessor) command(environment []string) *exec.Cmd {
	command := &exec.Cmd{Path: successor.Path, Args: successor.Args, Env: environment}
	command.Stdin, command.Stdout, command.Stderr = os.Stdin, os.Stdout, os.Stderr
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return command
}

// exit ends this process with code.
func (successor DetachedSuccessor) exit(code int) {
	if successor.Exit == nil {
		os.Exit(code)
	}
	successor.Exit(code)
}

// exitCode maps a successor's wait result to this process's exit status.
func exitCode(err error) int {
	var exited *exec.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &exited) && exited.ExitCode() >= 0:
		return exited.ExitCode()
	default:
		return 1
	}
}
