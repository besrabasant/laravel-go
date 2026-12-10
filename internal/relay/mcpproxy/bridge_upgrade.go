// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strconv"

	"app/internal/relay/bridgeupgrade"
)

// errNotConnected means the agent has not connected to the bridge yet.
var errNotConnected = errors.New("the agent has not connected to this bridge yet")

// bridgeUpgrade moves this bridge onto a newly installed binary in place,
// so a session keeps its tools and delivery without reconnecting. It first
// replaces the process image; when that is not possible it starts the new
// binary as a detached successor that serves the agent's streams itself,
// so this process can exit without taking the successor with it. Only when
// that fails too does it start the new binary as a child and forward to it.
type bridgeUpgrade struct {
	transport *bridgeupgrade.Transport
	stdio     *bridgeupgrade.StdioTransport
	binary    binaryReplacement
	// replaceImage replaces this process; it returns only on failure.
	replaceImage func(stdio *bridgeupgrade.StdioTransport, stopWorkers func()) error
	// detach starts a detached successor; it returns only on failure. Nil
	// skips this step.
	detach  func(stdio *bridgeupgrade.StdioTransport, stopWorkers func()) error
	starter func() (bridgeupgrade.ChildStarter, error)
}

// newBridgeUpgrade wraps the bridge's transport for a later handover.
func newBridgeUpgrade(stdio *bridgeTransport) bridgeUpgrade {
	transport := bridgeupgrade.NewTransport(stdio.transport)
	stdio.transport = transport
	return bridgeUpgrade{transport: transport, stdio: stdio.stdio, binary: runningBinary,
		replaceImage: replaceBridgeImage, detach: detachBridgeSuccessor, starter: newBridgeChild}
}

// watch waits until the binary was replaced and the connection is idle,
// then moves the bridge onto it. A session that turned busy meanwhile is
// left alone until the next check.
func (upgrade bridgeUpgrade) watch(ctx context.Context, stopWorkers func()) {
	for waitFor(ctx, binaryHandoverInterval) {
		conn := upgrade.transport.Connection()
		if conn != nil && conn.Idle() && upgrade.binary.Replaced() && upgrade.moveOnto(ctx, conn, stopWorkers) {
			return
		}
	}
}

// moveOnto replaces the image or, failing that, starts a detached
// successor; failing both, it stops this bridge's workers (so the new
// bridge can take the watcher lock, the live socket and the registration)
// and hands over to a child. It reports false only when the first attempt
// found the session busy, which the next check retries.
func (upgrade bridgeUpgrade) moveOnto(ctx context.Context, conn *bridgeupgrade.Connection, stopWorkers func()) bool {
	err := upgrade.replaceImage(upgrade.stdio, stopWorkers)
	if errors.Is(err, bridgeupgrade.ErrBusy) {
		return false
	}
	if upgrade.detach != nil {
		slog.Info("could not replace this bridge's image; starting a detached successor", "error", err)
		err = upgrade.detach(upgrade.stdio, stopWorkers)
	}
	slog.Info("could not move the bridge in place; starting the new agent-relay binary as a child", "error", err)
	stopWorkers()
	upgrade.handOver(ctx, conn)
	return true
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

// replaceBridgeImage runs the installed binary in this process, with this
// bridge's arguments and the agent's stdio, resuming its session.
func replaceBridgeImage(stdio *bridgeupgrade.StdioTransport, stopWorkers func()) error {
	return upgradeBridgeOnto(stdio, stopWorkers, func(path string) bridgeupgrade.ImageReplacer {
		return bridgeupgrade.ProcessImage{Path: path, Args: os.Args}
	})
}

// detachBridgeSuccessor runs the installed binary as an independent
// process that takes over the agent's stdio and resumes its session.
func detachBridgeSuccessor(stdio *bridgeupgrade.StdioTransport, stopWorkers func()) error {
	return upgradeBridgeOnto(stdio, stopWorkers, func(path string) bridgeupgrade.ImageReplacer {
		return bridgeupgrade.DetachedSuccessor{Path: path, Args: os.Args}
	})
}

// upgradeBridgeOnto freezes the session and hands it to the image built
// for the installed binary's path.
func upgradeBridgeOnto(stdio *bridgeupgrade.StdioTransport, stopWorkers func(), image func(path string) bridgeupgrade.ImageReplacer) error {
	session := stdio.Connection()
	path, err := os.Executable()
	if session == nil || err != nil {
		return errors.Join(errNotConnected, err)
	}
	return bridgeupgrade.InPlaceUpgrade{
		Session: session, Store: bridgeupgrade.InheritedResumeStore{},
		Image: image(path), Environment: bridgeEnvironment(), StopWorkers: stopWorkers,
	}.Replace()
}

// newBridgeChild runs the installed binary with this bridge's arguments,
// naming the agent process so the child serves the same session.
func newBridgeChild() (bridgeupgrade.ChildStarter, error) {
	path, err := os.Executable()
	return bridgeupgrade.ExecChild{Path: path, Args: os.Args[1:], Env: bridgeEnvironment()}, err
}

// bridgeEnvironment is this process's environment naming the agent process
// in AGENT_RELAY_SESSION_PID, for a bridge started from the new binary.
func bridgeEnvironment() []string {
	entry := sessionProcessEnvironment + "=" + strconv.Itoa(sessionProcess())
	return bridgeupgrade.WithEnvironmentEntry(os.Environ(), entry)
}
