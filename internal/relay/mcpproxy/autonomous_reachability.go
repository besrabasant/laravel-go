// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// childBridgeProbeTimeout bounds one reachability check. The child bridge
// authenticates to the relay and publishes its KeyPackage before it answers
// initialize, so this allows a network round trip but stays far below the
// five-minute turn limit.
const childBridgeProbeTimeout = 20 * time.Second

// childBridgeStderrLimit bounds how much bridge stderr is kept for the
// journal. The probe only runs initialize, so the bridge has read no
// messages and its stderr cannot contain message text.
const childBridgeStderrLimit = 300

// childBridgeProbe is the [replydelivery.RelayReachability] adapter: it
// starts the installation's relay bridge command and completes the MCP
// initialize handshake, then closes it. That is the exact command a Codex
// turn configures; Claude and Antigravity turns load the equivalent entry
// enrollment wrote into the user's MCP configuration. Like any bridge start,
// a probe authenticates and publishes a fresh KeyPackage before answering.
type childBridgeProbe struct {
	command childBridgeCommand
	timeout time.Duration
}

// newChildBridgeProbe checks the given bridge command with the default timeout.
func newChildBridgeProbe(command childBridgeCommand) childBridgeProbe {
	return childBridgeProbe{command: command, timeout: childBridgeProbeTimeout}
}

// CheckReachable returns nil once the child bridge answers initialize. The
// error names the failure and the last stderr line of the bridge, for
// example its refusal to start without the draft-PQ opt-in.
func (probe childBridgeProbe) CheckReachable(ctx context.Context) error {
	probeContext, cancel := context.WithTimeout(ctx, probe.timeout)
	defer cancel()
	stderr := &boundedTail{limit: childBridgeStderrLimit}
	command := exec.CommandContext(probeContext, probe.command.executable, probe.command.arguments...)
	command.Env = autonomousChildProcessEnvironment()
	command.Stderr = stderr
	transport := &mcp.CommandTransport{Command: command, TerminateDuration: time.Second}
	client := mcp.NewClient(&mcp.Implementation{Name: "agent-relay-reachability-probe", Version: "1.0.0"}, nil)
	session, err := client.Connect(probeContext, transport, nil)
	if err != nil {
		return childBridgeStartError(err, stderr.lastLine())
	}
	_ = session.Close()
	return nil
}

// childBridgeStartError combines the handshake error with the bridge's own reason.
func childBridgeStartError(err error, reason string) error {
	if reason == "" {
		return fmt.Errorf("child relay bridge did not initialize: %w", err)
	}
	return fmt.Errorf("child relay bridge did not initialize: %w (bridge: %s)", err, reason)
}

// boundedTail keeps only the last limit bytes written to it, so a chatty or
// hostile child cannot grow watcher memory.
type boundedTail struct {
	limit int
	data  []byte
}

// Write appends p and discards the oldest bytes beyond the limit.
func (tail *boundedTail) Write(p []byte) (int, error) {
	tail.data = append(tail.data, p...)
	if excess := len(tail.data) - tail.limit; excess > 0 {
		tail.data = tail.data[excess:]
	}
	return len(p), nil
}

// lastLine returns the last non-empty line, which carries the bridge's
// final error for a failed start.
func (tail *boundedTail) lastLine() string {
	lines := strings.Split(strings.TrimSpace(string(tail.data)), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
