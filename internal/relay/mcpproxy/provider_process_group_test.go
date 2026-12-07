// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build unix

package mcpproxy

import (
	"context"
	"errors"
	"flag"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"app/internal/relay"
	"app/internal/relay/replydelivery"
)

// processGroupTestRole selects what a re-executed test binary does. The
// parent test never sets it; the provider child sets it for its grandchild.
const processGroupTestRole = "AGENT_RELAY_PROCESS_GROUP_TEST_ROLE"

// processGroupTestExits tells the provider child to exit cleanly after
// starting its grandchild instead of blocking until it is cancelled.
const processGroupTestExits = "AGENT_RELAY_PROCESS_GROUP_TEST_EXITS"

// TestProviderTurnCancellationStopsProcessGroup cancels a turn whose
// provider started a grandchild and expects both to be gone.
func TestProviderTurnCancellationStopsProcessGroup(t *testing.T) {
	if runProcessGroupTestRole(t) {
		return
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	directory := t.TempDir()
	done := startProcessGroupTestTurn(ctx, t, directory, false)
	grandchild := waitForProcessGroupGrandchild(t, directory)
	cancel()
	assertAutonomousTestChildStopped(t, done)
	assertTestProcessGone(t, grandchild)
}

// processGroupTestIgnoresTerm makes the grandchild ignore SIGTERM and
// SIGHUP, as an observed Antigravity CLI did, so only SIGKILL stops it.
const processGroupTestIgnoresTerm = "AGENT_RELAY_PROCESS_GROUP_TEST_IGNORES_TERM"

// TestProviderTurnCancellationKillsGroupIgnoringSIGTERM expects the
// escalation to SIGKILL after the grace period.
func TestProviderTurnCancellationKillsGroupIgnoringSIGTERM(t *testing.T) {
	if runProcessGroupTestRole(t) {
		return
	}
	t.Setenv(processGroupTestIgnoresTerm, "1")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	directory := t.TempDir()
	done := startProcessGroupTestTurn(ctx, t, directory, false)
	grandchild := waitForProcessGroupGrandchild(t, directory)
	cancel()
	assertAutonomousTestChildStopped(t, done)
	assertTestProcessGone(t, grandchild)
}

// TestProviderTurnExitStopsLeftoverGroupMembers lets the provider exit
// cleanly while its grandchild keeps running, as a lingering MCP bridge
// would, and expects the turn cleanup to stop the grandchild.
func TestProviderTurnExitStopsLeftoverGroupMembers(t *testing.T) {
	if runProcessGroupTestRole(t) {
		return
	}
	directory := t.TempDir()
	done := startProcessGroupTestTurn(t.Context(), t, directory, true)
	grandchild := waitForProcessGroupGrandchild(t, directory)
	if err := <-done; !errors.Is(err, replydelivery.ErrSessionNotRecorded) {
		t.Fatalf("clean provider exit = %v", err)
	}
	assertTestProcessGone(t, grandchild)
}

// runProcessGroupTestRole performs the child or grandchild part when this
// binary was re-executed by a test, and reports whether it did.
func runProcessGroupTestRole(t *testing.T) bool {
	switch {
	case os.Getenv(processGroupTestRole) == "grandchild":
		ignoreTerminationIfRequested()
		writeProcessGroupTestFile(t, "grandchild.pid", strconv.Itoa(os.Getpid()))
		select {}
	case os.Getenv(autonomousChildEnvironment) == "1" && processGroupTestSelected(t):
		startProcessGroupTestGrandchild(t)
		if os.Getenv(processGroupTestExits) == "1" {
			return true
		}
		select {}
	}
	return false
}

// ignoreTerminationIfRequested lets the grandchild survive SIGTERM and
// SIGHUP when the test asks for a stubborn process.
func ignoreTerminationIfRequested() {
	if os.Getenv(processGroupTestIgnoresTerm) == "1" {
		signal.Ignore(syscall.SIGTERM, syscall.SIGHUP)
	}
}

// processGroupTestSelected reports whether the re-executed binary was asked
// to run exactly the current test.
func processGroupTestSelected(t *testing.T) bool {
	return flag.Lookup("test.run").Value.String() == "^"+t.Name()+"$"
}

// startProcessGroupTestGrandchild starts a long-running grandchild with no
// access to the provider's stdout, then waits until it recorded its PID.
func startProcessGroupTestGrandchild(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(binary, "-test.run=^"+t.Name()+"$")
	command.Env = append(os.Environ(), processGroupTestRole+"=grandchild")
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	waitForProcessGroupGrandchild(t, ".")
}

// startProcessGroupTestTurn runs this test binary as a fake provider turn.
func startProcessGroupTestTurn(ctx context.Context, t *testing.T, directory string, exits bool) <-chan error {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if exits {
		t.Setenv(processGroupTestExits, "1")
	}
	done := make(chan error, 1)
	bridge := autonomousBridge{client: relay.ClientCodex, sessions: map[int64]string{}}
	arguments := []string{"-test.run=^" + t.Name() + "$"}
	go func() {
		process := providerProcess{executable: binary, arguments: arguments, directory: directory}
		done <- executeAutonomousCommand(ctx, process, bridge, autonomousMessage{ID: 1, ConversationID: 1})
	}()
	return done
}

// waitForProcessGroupGrandchild returns the grandchild PID once recorded.
func waitForProcessGroupGrandchild(t *testing.T, directory string) int {
	t.Helper()
	path := filepath.Join(directory, "grandchild.pid")
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
			pid, err := strconv.Atoi(string(data))
			if err == nil {
				return pid
			}
		}
	}
	t.Fatal("provider test grandchild did not start")
	return 0
}

// writeProcessGroupTestFile writes a marker atomically so readers never see
// a partial PID.
func writeProcessGroupTestFile(t *testing.T, name, content string) {
	if err := os.WriteFile(name+".tmp", []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(name+".tmp", name); err != nil {
		t.Fatal(err)
	}
}

// assertTestProcessGone waits until the test's own grandchild has exited.
// A zombie awaiting its new parent's reap counts as gone.
func assertTestProcessGone(t *testing.T, pid int) {
	t.Helper()
	for deadline := time.Now().Add(providerTerminationGrace + 2*time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if testProcessGone(pid) {
			return
		}
	}
	t.Fatalf("provider grandchild %d survived the turn", pid)
}

// testProcessGone probes only with signal 0, which delivers nothing.
func testProcessGone(pid int) bool {
	if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
		return true
	}
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	return err == nil && strings.Contains(string(stat), ") Z ")
}
