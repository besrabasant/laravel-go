// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"log/slog"
	"os"
	"strconv"

	"app/internal/relay/bridgeupgrade"
)

// bridgeUpgrade moves this bridge onto a newly installed binary in place,
// so a session keeps its tools and delivery without reconnecting.
type bridgeUpgrade struct {
	transport *bridgeupgrade.Transport
	binary    binaryReplacement
	starter   func() (bridgeupgrade.ChildStarter, error)
}

// newBridgeUpgrade wraps the bridge's transport for a later handover.
func newBridgeUpgrade(stdio *bridgeTransport) bridgeUpgrade {
	transport := bridgeupgrade.NewTransport(stdio.transport)
	stdio.transport = transport
	return bridgeUpgrade{transport: transport, binary: runningBinary, starter: newBridgeChild}
}

// watch waits until the binary was replaced and the connection is idle,
// then stops this bridge's workers (so the new bridge can take the watcher
// lock, the live socket and the registration) and hands over.
func (upgrade bridgeUpgrade) watch(ctx context.Context, stopWorkers func()) {
	for waitFor(ctx, binaryHandoverInterval) {
		conn := upgrade.transport.Connection()
		if conn != nil && conn.Idle() && upgrade.binary.Replaced() {
			stopWorkers()
			upgrade.handOver(ctx, conn)
			return
		}
	}
}

// handOver starts the new bridge and forwards the connection to it; on
// failure this bridge keeps serving its tools.
func (upgrade bridgeUpgrade) handOver(ctx context.Context, conn *bridgeupgrade.Connection) {
	starter, err := upgrade.starter()
	if err == nil {
		err = startAndHandOver(ctx, starter, conn)
	}
	if err != nil {
		slog.Warn("move the bridge onto the new agent-relay binary; reconnect the agent's MCP server to finish", "error", err)
		return
	}
	slog.Info("agent-relay binary was replaced; this bridge now forwards to a bridge on the new binary")
}

// startAndHandOver starts the child and hands the connection to it.
func startAndHandOver(ctx context.Context, starter bridgeupgrade.ChildStarter, conn *bridgeupgrade.Connection) error {
	child, err := starter.Start(ctx)
	if err != nil {
		return err
	}
	if err := conn.HandOver(ctx, child); err != nil {
		_ = child.Close()
		return err
	}
	return nil
}

// newBridgeChild runs the installed binary with this bridge's arguments,
// naming the agent process so the child serves the same session.
func newBridgeChild() (bridgeupgrade.ChildStarter, error) {
	path, err := os.Executable()
	env := append(os.Environ(), sessionProcessEnvironment+"="+strconv.Itoa(sessionProcess()))
	return bridgeupgrade.ExecChild{Path: path, Args: os.Args[1:], Env: env}, err
}
