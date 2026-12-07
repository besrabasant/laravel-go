// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"flag"
	"os"
	"path/filepath"
	"testing"
	"time"

	"app/internal/relay"
)

// TestAutonomousRuntimeCancellationStopsOnlyProviderChild verifies cancellation stays process-scoped.
func TestAutonomousRuntimeCancellationStopsOnlyProviderChild(t *testing.T) {
	if isAutonomousRuntimeTestChild() {
		markAutonomousRuntimeChildReady(t)
		select {}
	}
	assertProviderChildCancellation(t)
}

// isAutonomousRuntimeTestChild selects the subprocess-only branch of the test binary.
func isAutonomousRuntimeTestChild() bool {
	runFlag := flag.Lookup("test.run")
	return os.Getenv("AGENT_RELAY_AUTONOMOUS_CHILD") == "1" && runFlag.Value.String() == "^TestAutonomousRuntimeCancellationStopsOnlyProviderChild$"
}

// markAutonomousRuntimeChildReady gives the parent a race-free cancellation point.
func markAutonomousRuntimeChildReady(t *testing.T) {
	t.Helper()
	if err := os.WriteFile("child-ready", []byte("ready"), 0600); err != nil {
		t.Fatal(err)
	}
}

// assertProviderChildCancellation cancels one fake provider process and remains alive to assert success.
func assertProviderChildCancellation(t *testing.T) {
	t.Helper()
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	assertChildProcessCanceled(t, binary, t.TempDir())
}

// assertChildProcessCanceled waits for a child handshake, cancels it, and confirms only it exits.
func assertChildProcessCanceled(t *testing.T, binary, directory string) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := startAutonomousTestChild(ctx, binary, directory)
	waitForAutonomousTestChild(t, directory)
	cancel()
	assertAutonomousTestChildStopped(t, done)
}

// startAutonomousTestChild executes this test binary as an isolated long-running provider.
func startAutonomousTestChild(ctx context.Context, binary, directory string) <-chan error {
	done := make(chan error, 1)
	arguments := []string{"-test.run=^TestAutonomousRuntimeCancellationStopsOnlyProviderChild$"}
	bridge := autonomousBridge{client: relay.ClientCodex, sessions: map[int64]string{}}
	go func() {
		process := providerProcess{executable: binary, arguments: arguments, directory: directory}
		done <- executeAutonomousCommand(ctx, process, bridge, autonomousMessage{ID: 1, ConversationID: 1})
	}()
	return done
}

// waitForAutonomousTestChild waits for its readiness marker without contacting a live provider.
func waitForAutonomousTestChild(t *testing.T, directory string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(filepath.Join(directory, "child-ready")); err == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("provider test child did not start")
}

// assertAutonomousTestChildStopped confirms bridge cancellation ended only its provider subprocess.
func assertAutonomousTestChildStopped(t *testing.T, done <-chan error) {
	t.Helper()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("canceled provider child exited successfully")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("provider child remained alive after bridge cancellation")
	}
}
