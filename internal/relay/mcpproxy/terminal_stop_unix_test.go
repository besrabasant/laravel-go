// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build unix

package mcpproxy

import (
	"context"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

// terminalStopChildEnvironment marks the re-executed test process that
// suspends itself.
const terminalStopChildEnvironment = "AGENT_RELAY_TERMINAL_STOP_CHILD"

// TestBridgeKeepsRunningWhenWindowIsSuspended checks that Ctrl+Z's signal
// does not freeze a bridge that keeps the watcher.
func TestBridgeKeepsRunningWhenWindowIsSuspended(t *testing.T) {
	if os.Getenv(terminalStopChildEnvironment) == "1" {
		suspendSelfAndExit()
	}
	command := exec.Command(os.Args[0], "-test.run=^TestBridgeKeepsRunningWhenWindowIsSuspended$")
	command.Env = append(os.Environ(), terminalStopChildEnvironment+"=1")
	// The child leads its own process group under this process, as a bridge
	// sits under its agent window. The kernel discards stop signals sent to
	// an orphaned process group, which would let the test pass without the fix.
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := runWithin(t, command, 10*time.Second); err != nil {
		t.Fatalf("suspended bridge did not keep running: %v", err)
	}
}

// suspendSelfAndExit sends this process the terminal stop signal and exits
// cleanly only if it was not frozen by it.
func suspendSelfAndExit() {
	ctx, cancel := context.WithCancel(context.Background())
	keepAwakeOnTerminalStop(ctx)
	_ = syscall.Kill(os.Getpid(), syscall.SIGTSTP)
	time.Sleep(200 * time.Millisecond)
	cancel()
	os.Exit(0)
}

// runWithin runs the command and kills it when it does not finish in time,
// which is how a frozen child shows up.
func runWithin(t *testing.T, command *exec.Cmd, limit time.Duration) error {
	t.Helper()
	if err := command.Start(); err != nil {
		t.Fatalf("start child: %v", err)
	}
	timer := time.AfterFunc(limit, func() { _ = command.Process.Kill() })
	defer timer.Stop()
	return command.Wait()
}
