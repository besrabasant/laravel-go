// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"runtime"
	"time"

	"app/internal/relay"
	"app/internal/relay/livesession"
	"app/internal/relay/providersession"
)

// startLiveSelfRegistration registers this bridge's own session when the
// bridge runs with --live-session-delivery and at least one
// --live-session-peer. The returned stop ends it and waits until its
// registration is cleared, so the clear happens before the bridge exits.
func startLiveSelfRegistration(ctx context.Context, client relay.AgentClient, installationID string, options SecureBridgeOptions) (stop func()) {
	registration, err := newLiveSelfRegistration(client, installationID, options)
	if err != nil {
		if !errors.Is(err, errNoSelfRegistration) {
			slog.Warn("prepare live self-registration", "error", err)
		}
		return func() {}
	}
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); registration.run(ctx) }()
	return func() { cancel(); <-done }
}

// errNoSelfRegistration means the bridge was not asked to register itself.
var errNoSelfRegistration = errors.New("live self-registration not requested")

// newLiveSelfRegistration wires the provider's locator and the
// installation's registration file.
func newLiveSelfRegistration(client relay.AgentClient, installationID string, options SecureBridgeOptions) (liveSelfRegistration, error) {
	if !options.LiveSessionDelivery || len(options.LivePeers) == 0 {
		return liveSelfRegistration{}, errNoSelfRegistration
	}
	locate, err := ownSessionLocator(client)
	if err != nil {
		return liveSelfRegistration{}, err
	}
	id, err := newLiveRegistrationID()
	if err != nil {
		return liveSelfRegistration{}, err
	}
	store, err := OpenLiveSessionFile(installationID, client)
	return liveSelfRegistration{id: id, locate: locate, store: store, peers: options.LivePeers, now: time.Now,
		attempts: selfRegistrationAttempts, retryDelay: selfRegistrationRetryDelay,
		presence: ownSessionPresence(client), interval: selfRegistrationPresenceInterval}, err
}

// ownSessionLocator selects the locator for the provider that started this
// bridge. Antigravity has no session to push into; it is offered messages
// through the watch file while its own watcher runs.
func ownSessionLocator(client relay.AgentClient) (liveTargetLocator, error) {
	switch client {
	case relay.ClientClaude:
		return newClaudeParentSession()
	case relay.ClientCodex:
		return newCodexServedThread()
	case relay.ClientAntigravity:
		return antigravityWatchSession{}, nil
	}
	return nil, errors.New("live self-registration supports Claude, Codex and Antigravity only")
}

// ownSessionPresence returns the presence check for Codex, whose bridge
// outlives the window; Claude's bridge exits with the session.
func ownSessionPresence(client relay.AgentClient) liveSessionPresence {
	if client != relay.ClientCodex {
		return nil
	}
	directory, _ := os.Getwd()
	return codexWindowPresence{attendance: livesession.NewProcCodexAttendance(), socket: livesession.LinkedOwnerOnlySocket{}, directory: directory}
}

// newClaudeParentSession reads the parent Claude Code process. It needs
// Linux, where the parent's command line is readable; elsewhere a print-mode
// parent could not be told apart, so the bridge does not self-register.
func newClaudeParentSession() (liveTargetLocator, error) {
	if runtime.GOOS != "linux" {
		return nil, errors.New("Claude self-registration needs Linux to read the parent's command line")
	}
	directory, err := providersession.ClaudeSessionRegistryDirectory()
	registry := providersession.NewClaudeSessionRegistryProbe(directory)
	return claudeParentSession{registry: registry, launch: livesession.ProcClaudeLaunchCheck{}, parentPID: sessionProcess()}, err
}

// newCodexServedThread locates the thread from the daemon's stable socket
// and this process's working directory.
func newCodexServedThread() (liveTargetLocator, error) {
	socket, err := codexControlSocketPath()
	if err != nil {
		return nil, err
	}
	directory, err := os.Getwd()
	finder := livesession.NewCodexThreadFinder(livesession.WebSocketAppServerDialer{}, livesession.LinkedOwnerOnlySocket{})
	selection := codexThreadSelection{patience: selfRegistrationAttempts}
	return &codexServedThread{finder: finder, socketPath: socket, directory: directory, selection: selection}, err
}
