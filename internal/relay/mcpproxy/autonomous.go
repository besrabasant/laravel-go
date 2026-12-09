// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/gofrs/flock"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay"
	"app/internal/relay/replydelivery"
)

// autonomousPollInterval bounds normal inbox detection latency for an open bridge.
const autonomousPollInterval = 5 * time.Second

// autonomousInboxReconcileInterval is the longest wait between inbox reads
// when no Socket.IO wake arrives.
const autonomousInboxReconcileInterval = 5 * time.Second

// autonomousPollFailureLimit restarts a watcher after repeated inbox transport failures.
const autonomousPollFailureLimit = 3

// autonomousBridge carries the local provider identity and secure relay connection.
type autonomousBridge struct {
	client         relay.AgentClient // Provider whose CLI runs reply turns.
	relayURL       string            // Relay base URL the child bridge connects to.
	token          string            // Bearer token for the Socket.IO wake channel only.
	installationID string            // Local enrollment that child bridges reuse.
	// allowExperimentalPQMLS mirrors the parent bridge's own
	// --allow-experimental-pq-mls opt-in. Child bridges that the watcher
	// configures itself refuse to start without it, so it is passed on only
	// when the parent has it.
	allowExperimentalPQMLS bool
	// replyFromWorkingSession mirrors the parent bridge's
	// --reply-from-working-session opt-in: reply turns fork the registered
	// working session instead of running fresh.
	replyFromWorkingSession bool
	// membership confirms from the local MLS roster that a conversation is
	// direct with the sender before a fork; nil means no fork can run.
	membership replydelivery.ConversationMembership
	// liveSessionDelivery mirrors the parent bridge's
	// --live-session-delivery opt-in: messages are first offered to the
	// open session the user registered.
	liveSessionDelivery bool
	// liveClaimTimeout is how long an offered message may stay
	// unacknowledged; zero selects the core default.
	liveClaimTimeout time.Duration
	// rateLimits are the delivery core's per-peer hourly budgets.
	rateLimits replydelivery.PeerRateLimits
	// roster supplies the sender pins that prove the MLS sender of forks
	// and live pushes and label the pushes.
	roster      groupRoster
	sessions    map[int64]string // Provider session ID per relay conversation.
	sessionPath string           // Owner-only file that persists sessions.
}

// startAutonomousInbox attempts one worker start and returns its completion channel and ownership result.
// A bridge whose binary was replaced on disk does not start a watcher, and
// a running watcher stops once that happens, so a bridge started from the
// new binary takes over without the user stopping old processes.
func startAutonomousInbox(ctx context.Context, server *mcp.Server, bridge autonomousBridge) (<-chan error, bool, error) {
	if autonomousWorkerDisabled() || runningBinary.Replaced() {
		return nil, false, nil
	}
	lock, files, sessions, err := prepareAutonomousWorker(bridge.installationID)
	if err != nil || lock == nil {
		return nil, false, err
	}
	bridge.sessions, bridge.sessionPath = sessions, files.sessionPath
	return startReplaceableWorker(ctx, server, bridge, files, lock)
}

// runningBinary detects a replaced agent-relay binary.
var runningBinary binaryReplacement = procBinaryReplacement{}

// startReplaceableWorker runs the worker under a context the binary
// replacement check cancels.
func startReplaceableWorker(ctx context.Context, server *mcp.Server, bridge autonomousBridge, files autonomousWatcherFiles, lock *flock.Flock) (<-chan error, bool, error) {
	workerCtx, cancel := context.WithCancel(ctx)
	done, err := connectAutonomousWorker(workerCtx, server, bridge, files, lock)
	if err != nil {
		cancel()
		return nil, false, err
	}
	go stopOnBinaryReplacement(workerCtx, cancel, runningBinary, binaryHandoverInterval)
	return cancelWhenDone(done, cancel), true, nil
}

// prepareAutonomousWorker acquires the per-installation lock and restores
// provider sessions. Retry state is restored by the reply delivery core.
func prepareAutonomousWorker(installationID string) (*flock.Flock, autonomousWatcherFiles, map[int64]string, error) {
	lock, files, err := acquireAutonomousLock(installationID)
	if err != nil || lock == nil {
		return lock, files, nil, err
	}
	sessions, err := loadAutonomousSessions(files.sessionPath)
	if err != nil {
		_ = lock.Unlock()
		return nil, files, nil, err
	}
	return lock, files, sessions, nil
}

// connectAutonomousWorker attaches a polling client and reports completion after releasing its lease.
func connectAutonomousWorker(ctx context.Context, server *mcp.Server, bridge autonomousBridge, files autonomousWatcherFiles, lock *flock.Flock) (<-chan error, error) {
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		_ = lock.Unlock()
		return nil, fmt.Errorf("connect autonomous inbox client: %w", err)
	}
	done := make(chan error, 1)
	go func() {
		defer lock.Unlock()
		done <- runAutonomousInbox(ctx, serverSession, clientTransport, bridge, files)
	}()
	return done, nil
}

// autonomousWorkerDisabled prevents a triggered agent process from spawning another watcher.
func autonomousWorkerDisabled() bool {
	return os.Getenv(autonomousChildEnvironment) == "1"
}

// acquireAutonomousLock ensures one poller runs for each enrolled installation
// and returns the files that poller owns while it holds the lock.
func acquireAutonomousLock(installationID string) (*flock.Flock, autonomousWatcherFiles, error) {
	files, err := prepareAutonomousWatcherFiles(installationID)
	if err != nil {
		return nil, files, err
	}
	lock, err := tryAutonomousLock(files.lockPath)
	return lock, files, err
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
func runAutonomousInbox(ctx context.Context, serverSession *mcp.ServerSession, transport mcp.Transport, bridge autonomousBridge, files autonomousWatcherFiles) error {
	defer serverSession.Close()
	session, err := connectAutonomousClient(ctx, transport)
	if err != nil {
		slog.Error("connect autonomous relay inbox", "error", err)
		return fmt.Errorf("connect autonomous relay inbox: %w", err)
	}
	defer session.Close()
	delivery, err := newAutonomousReplyDelivery(session, bridge, files)
	if err != nil {
		return err
	}
	return processAutonomousInbox(ctx, delivery, bridge)
}

// connectAutonomousClient connects a local MCP client to the secure bridge.
func connectAutonomousClient(ctx context.Context, transport mcp.Transport) (*mcp.ClientSession, error) {
	client := mcp.NewClient(&mcp.Implementation{Name: autonomousWorkerClientName, Version: "1.0.0"}, nil)
	return client.Connect(ctx, transport, nil)
}

// processAutonomousInbox drives reply delivery from Socket.IO wakes and the
// five-second reconciliation until the host closes its MCP bridge.
func processAutonomousInbox(ctx context.Context, delivery *replydelivery.ReplyDelivery, bridge autonomousBridge) error {
	wakeups := make(chan struct{}, 1)
	client, err := connectAutonomousWakeClient(ctx, bridge, wakeups)
	if err != nil {
		slog.Warn("connect autonomous Socket.IO wake client; retaining inbox polling", "error", err)
	} else {
		defer client.Close()
	}
	wait := func(waitContext context.Context) { waitForAutonomousWake(waitContext, wakeups) }
	return processAutonomousInboxWith(ctx, deliverAutonomousReplies(delivery), wait)
}

// deliverAutonomousReplies adapts one core delivery pass to the poll loop and
// logs failures without message contents.
func deliverAutonomousReplies(delivery *replydelivery.ReplyDelivery) autonomousInboxPoll {
	return func(ctx context.Context) error {
		err := delivery.DeliverPending(ctx)
		if err != nil {
			slog.Warn("poll autonomous relay inbox", "error", err)
		}
		return err
	}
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
