// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// fakeBridgeEnvironment makes the test binary act as a relay bridge child.
const fakeBridgeEnvironment = "AGENT_RELAY_TEST_FAKE_BRIDGE"

// TestFakeRelayBridgeProcess is the child side of the reachability test: it
// answers MCP initialize on stdio like a working bridge. It does nothing in
// a normal test run.
func TestFakeRelayBridgeProcess(t *testing.T) {
	if os.Getenv(fakeBridgeEnvironment) != "serve" {
		t.Skip("runs only as a reachability probe child")
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "fake-relay-bridge", Version: "1.0.0"}, nil)
	_ = server.Run(t.Context(), &mcp.StdioTransport{})
}

// TestChildBridgeProbeAcceptsBridgeThatInitializes checks the success path
// against a real stdio MCP server process.
func TestChildBridgeProbeAcceptsBridgeThatInitializes(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakeBridgeEnvironment, "serve")
	command := childBridgeCommand{executable: binary, arguments: []string{"-test.run=^TestFakeRelayBridgeProcess$"}}
	if err := newChildBridgeProbe(command).CheckReachable(t.Context()); err != nil {
		t.Fatalf("working bridge reported unreachable: %v", err)
	}
}

// TestChildBridgeProbeReportsBridgeThatExits reproduces a bridge refusing to
// start (for example without the draft-PQ opt-in) and checks its reason is kept.
func TestChildBridgeProbeReportsBridgeThatExits(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX shell script as the fake bridge")
	}
	script := filepath.Join(t.TempDir(), "agent-relay")
	body := "#!/bin/sh\necho 'MLS currently requires a draft-only PQ suite' >&2\nexit 1\n"
	if err := os.WriteFile(script, []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
	probe := childBridgeProbe{command: childBridgeCommand{executable: script}, timeout: 5 * time.Second}
	err := probe.CheckReachable(t.Context())
	if err == nil || !strings.Contains(err.Error(), "draft-only PQ suite") {
		t.Fatalf("exiting bridge error = %v", err)
	}
}

// TestBoundedTailKeepsOnlyRecentOutput limits retained child stderr.
func TestBoundedTailKeepsOnlyRecentOutput(t *testing.T) {
	tail := &boundedTail{limit: 8}
	_, _ = tail.Write([]byte("first line\nlast\n"))
	if len(tail.data) != 8 || tail.lastLine() != "last" {
		t.Fatalf("tail = %q, last line %q", tail.data, tail.lastLine())
	}
}
