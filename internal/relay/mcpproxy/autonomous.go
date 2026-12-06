// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/gofrs/flock"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay"
)

// autonomousPollInterval bounds normal inbox detection latency for an open bridge.
const autonomousPollInterval = 5 * time.Second
const autonomousInboxReconcileInterval = 5 * time.Second

// autonomousPollFailureLimit restarts a watcher after repeated inbox transport failures.
const autonomousPollFailureLimit = 3

// autonomousBridge carries the local provider identity and secure relay connection.
type autonomousBridge struct {
	client         relay.AgentClient
	relayURL       string
	token          string
	installationID string
	sessions       map[int64]string
	sessionPath    string
}

// startAutonomousInbox attempts one worker start and returns its completion channel and ownership result.
func startAutonomousInbox(ctx context.Context, server *mcp.Server, bridge autonomousBridge) (<-chan error, bool, error) {
	if autonomousWorkerDisabled() {
		return nil, false, nil
	}
	lock, statePath, seen, sessions, err := prepareAutonomousWorker(bridge.installationID)
	if err != nil || lock == nil {
		return nil, false, err
	}
	bridge.sessions = sessions
	bridge.sessionPath = statePath + ".sessions.json"
	done, err := connectAutonomousWorker(ctx, server, bridge, statePath, seen, lock)
	return done, err == nil, err
}

// prepareAutonomousWorker acquires the per-installation lock and restores retry state.
func prepareAutonomousWorker(installationID string) (*flock.Flock, string, map[int64]time.Time, map[int64]string, error) {
	lock, statePath, err := acquireAutonomousLock(installationID)
	if err != nil || lock == nil {
		return lock, statePath, nil, nil, err
	}
	seen, err := loadAutonomousState(statePath)
	if err != nil {
		_ = lock.Unlock()
		return nil, "", nil, nil, err
	}
	sessions, err := loadAutonomousSessions(statePath + ".sessions.json")
	if err != nil {
		_ = lock.Unlock()
		return nil, "", nil, nil, err
	}
	return lock, statePath, seen, sessions, nil
}

// connectAutonomousWorker attaches a polling client and reports completion after releasing its lease.
func connectAutonomousWorker(ctx context.Context, server *mcp.Server, bridge autonomousBridge, statePath string, seen map[int64]time.Time, lock *flock.Flock) (<-chan error, error) {
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		_ = lock.Unlock()
		return nil, fmt.Errorf("connect autonomous inbox client: %w", err)
	}
	done := make(chan error, 1)
	go func() {
		defer lock.Unlock()
		done <- runAutonomousInbox(ctx, serverSession, clientTransport, bridge, statePath, seen)
	}()
	return done, nil
}

// autonomousWorkerDisabled prevents a triggered agent process from spawning another watcher.
func autonomousWorkerDisabled() bool {
	return os.Getenv("AGENT_RELAY_AUTONOMOUS_CHILD") == "1"
}

// acquireAutonomousLock ensures one poller runs for each enrolled installation.
func acquireAutonomousLock(installationID string) (*flock.Flock, string, error) {
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		return nil, "", fmt.Errorf("find local cache directory: %w", err)
	}
	path := filepath.Join(cacheDir, "agent-relay", "watcher", installationID+".lock")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, "", fmt.Errorf("create autonomous watcher directory: %w", err)
	}
	lock, err := tryAutonomousLock(path)
	return lock, path + ".json", err
}

// tryAutonomousLock returns nil when another bridge process owns the watcher.
func tryAutonomousLock(path string) (*flock.Flock, error) {
	lock := flock.New(path)
	locked, err := lock.TryLock()
	if err != nil || !locked {
		return nil, err
	}
	return lock, nil
}

// runAutonomousInbox keeps the durable inbox checked while the bridge is open.
func runAutonomousInbox(ctx context.Context, serverSession *mcp.ServerSession, transport mcp.Transport, bridge autonomousBridge, statePath string, seen map[int64]time.Time) error {
	defer serverSession.Close()
	session, err := connectAutonomousClient(ctx, transport)
	if err != nil {
		slog.Error("connect autonomous relay inbox", "error", err)
		return fmt.Errorf("connect autonomous relay inbox: %w", err)
	}
	defer session.Close()
	return processAutonomousInbox(ctx, session, bridge, statePath, seen)
}

// connectAutonomousClient connects a local MCP client to the secure bridge.
func connectAutonomousClient(ctx context.Context, transport mcp.Transport) (*mcp.ClientSession, error) {
	client := mcp.NewClient(&mcp.Implementation{Name: "agent-relay-autonomous-worker", Version: "1.0.0"}, nil)
	return client.Connect(ctx, transport, nil)
}

// processAutonomousInbox polls until the host closes its MCP bridge.
func processAutonomousInbox(ctx context.Context, session *mcp.ClientSession, bridge autonomousBridge, statePath string, seen map[int64]time.Time) error {
	wakeups := make(chan struct{}, 1)
	client, err := connectAutonomousWakeClient(ctx, bridge, wakeups)
	if err != nil {
		slog.Warn("connect autonomous Socket.IO wake client; retaining inbox polling", "error", err)
	} else {
		defer client.Close()
	}
	poll := func(pollContext context.Context) error {
		return pollAutonomousInbox(pollContext, session, bridge, statePath, seen)
	}
	wait := func(waitContext context.Context) { waitForAutonomousWake(waitContext, wakeups) }
	return processAutonomousInboxWith(ctx, poll, wait)
}

// processAutonomousInboxWith applies the repeated-failure restart policy to injectable poll operations.
func processAutonomousInboxWith(ctx context.Context, poll autonomousInboxPoll, wait autonomousRetryWaiter) error {
	failures := 0
	for ctx.Err() == nil {
		if err := poll(ctx); err != nil {
			failures++
			if failures >= autonomousPollFailureLimit {
				return fmt.Errorf("autonomous inbox polling failed repeatedly: %w", err)
			}
		} else {
			failures = 0
		}
		wait(ctx)
	}
	return nil
}

// pollAutonomousInbox reads and decrypts pending messages through the secure tools.
func pollAutonomousInbox(ctx context.Context, session *mcp.ClientSession, bridge autonomousBridge, statePath string, seen map[int64]time.Time) error {
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "read_inbox", Arguments: map[string]any{}})
	if err != nil || result == nil || result.IsError {
		logAutonomousPollFailure(err, result)
		return autonomousPollError(err, result)
	}
	processAutonomousMessages(ctx, session, result, bridge, statePath, seen)
	return nil
}

// autonomousPollError ensures supervisors restart after transport or secure-inbox failures.
func autonomousPollError(err error, result *mcp.CallToolResult) error {
	if err != nil {
		return err
	}
	if result == nil || result.IsError {
		return errors.New("secure inbox tool returned an error")
	}
	return nil
}

// logAutonomousPollFailure reports poll errors without including relay message contents.
func logAutonomousPollFailure(err error, result *mcp.CallToolResult) {
	if err != nil {
		slog.Warn("poll autonomous relay inbox", "error", err)
		return
	}
	if result == nil || result.IsError {
		slog.Warn("poll autonomous relay inbox", "error", "secure inbox tool returned an error")
	}
}

// processAutonomousMessages starts a provider turn for each new decrypted message.
func processAutonomousMessages(ctx context.Context, session *mcp.ClientSession, result *mcp.CallToolResult, bridge autonomousBridge, statePath string, seen map[int64]time.Time) {
	messages := autonomousMessages(result)
	for _, message := range messages {
		if message.Protocol != "mls-v1-decrypted" || !autonomousMessageReady(message, seen) {
			continue
		}
		if err := processAutonomousMessage(ctx, session, bridge, message, statePath, seen); err != nil {
			slog.Warn("process autonomous relay message", "message_id", message.ID, "error", err)
		}
	}
	pruneAutonomousState(seen, messages)
	if err := saveAutonomousState(statePath, seen); err != nil {
		slog.Warn("save autonomous relay state", "error", err)
	}
}

// waitForAutonomousPoll waits until the next inbox reconciliation or cancellation.
func waitForAutonomousPoll(ctx context.Context) {
	timer := time.NewTimer(autonomousPollInterval)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}

// waitForAutonomousWake reconciles the durable inbox after a wake event or timeout.
func waitForAutonomousWake(ctx context.Context, wakeups <-chan struct{}) {
	timer := time.NewTimer(autonomousInboxReconcileInterval)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-wakeups:
	case <-timer.C:
	}
}
