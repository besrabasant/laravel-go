// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"errors"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay"
)

// errAutonomousWatcherAlreadyRunning tells supervisors to retry after releasing the competing lock.
var errAutonomousWatcherAlreadyRunning = errors.New("another relay watcher owns this installation")

// RunAutonomousService runs the durable inbox worker without an interactive MCP stdio session.
// It is intended for an OS service manager such as systemd, which can restart it after failure.
func RunAutonomousService(ctx context.Context, relayURL, token string, client relay.AgentClient, crypto CryptoHelper) error {
	remote, err := ConnectRemote(ctx, relayURL, token)
	if err != nil {
		return err
	}
	defer remote.Close()
	return runAutonomousService(ctx, remote, relayURL, client, crypto)
}

// runAutonomousService initializes the secure tool bridge and waits for worker health to change.
func runAutonomousService(ctx context.Context, remote *mcp.ClientSession, relayURL string, client relay.AgentClient, crypto CryptoHelper) error {
	crypto, err := prepareSecureIdentity(ctx, remote, client, crypto)
	if err != nil {
		return err
	}
	server, err := NewSecureForwardingServer(ctx, remote, crypto)
	if err != nil {
		return err
	}
	return startAutonomousServiceWorker(ctx, server, remote, relayURL, client, crypto)
}

// startAutonomousServiceWorker starts package maintenance and requires exclusive inbox ownership.
func startAutonomousServiceWorker(ctx context.Context, server *mcp.Server, remote *mcp.ClientSession, relayURL string, client relay.AgentClient, crypto CryptoHelper) error {
	bridge := autonomousBridge{client: client, relayURL: relayURL, installationID: crypto.InstallationID}
	done, started, err := startAutonomousInbox(ctx, server, bridge)
	if err != nil || !started {
		return awaitAutonomousServiceWorker(ctx, done, started, err)
	}
	stopRefresh := startKeyPackageRefresh(ctx, remote, crypto)
	defer stopRefresh()
	return awaitAutonomousServiceWorker(ctx, done, started, err)
}

// awaitAutonomousServiceWorker reports startup conflicts and joins the worker on shutdown.
func awaitAutonomousServiceWorker(ctx context.Context, done <-chan error, started bool, err error) error {
	if err != nil {
		return err
	}
	if !started || done == nil {
		return errAutonomousWatcherAlreadyRunning
	}
	select {
	case <-ctx.Done():
		return nil
	case err := <-done:
		return autonomousWorkerExitError(err)
	}
}

// autonomousWorkerExitError makes unexpected clean worker exits restartable by service managers.
func autonomousWorkerExitError(err error) error {
	if err == nil {
		return errors.New("autonomous relay watcher exited unexpectedly")
	}
	return fmt.Errorf("autonomous relay watcher stopped: %w", err)
}
