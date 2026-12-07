// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import (
	"context"
	"time"
)

// RelayInbox lists the messages still pending in this agent's durable inbox.
// The core uses it both to find work and, after a turn, to verify the turn
// acknowledged its message (an acknowledged message is no longer listed).
// Adapter: the bridge's secure read_inbox tool.
type RelayInbox interface {
	PendingMessages(ctx context.Context) ([]Message, error)
}

// RelayReachability checks that a reply turn will be able to reach the relay
// before a model turn is spent on it. An error means the turn would start
// without relay tools; its text is journaled, so it must not contain message
// content. Adapter: start the child bridge and run MCP initialize.
type RelayReachability interface {
	CheckReachable(ctx context.Context) error
}

// ReplyTurnLauncher runs one fresh per-conversation provider turn and
// returns when the turn ends. A nil error means the process exited cleanly,
// not that the message was handled; the core checks the inbox for that.
// Adapters wrap [ErrTurnTimedOut] when the turn exceeds its own time limit,
// wrap [ErrSessionNotRecorded] when a clean run reported no resumable
// session, and may tag other errors with [NewTurnFailure]. Adapter: the
// provider CLI runner, with Claude, Codex, and Antigravity argument builders.
type ReplyTurnLauncher interface {
	LaunchTurn(ctx context.Context, turn FreshTurn) error
}

// WorkingSessionForker runs one reply turn as a fork of the agent's working
// session, so the turn sees that session's context but never writes into
// it. It follows the [ReplyTurnLauncher] error contract and additionally
// wraps [ErrForkNotStarted] when the fork never started. Adapters exist only
// for providers that can fork; a provider without one is never asked.
// Adapters: the Claude and Codex CLI fork commands.
type WorkingSessionForker interface {
	ForkTurn(ctx context.Context, turn ForkedTurn) error
}

// WorkingSessions tells the core which working session to fork. It returns
// [ErrNoWorkingSession] when none is registered and
// [ErrWorkingDirectoryMissing] when the registered directory is gone; any
// other error means the registration is unreadable or invalid. Adapter: an
// owner-only file beside the watcher lock.
type WorkingSessions interface {
	CurrentWorkingSession() (WorkingSession, error)
}

// WorkingSessionRegistration is the driving port through which the agent
// records or removes the session reply turns fork. Adapter: the bridge's
// register_working_session and clear_working_session MCP tools call it.
type WorkingSessionRegistration interface {
	RegisterWorkingSession(session WorkingSession) error
	ClearWorkingSession() error
}

// DeliveryState persists retry deadlines across bridge restarts so a message
// is not retried early after a crash. Adapter: the watcher's JSON state file.
type DeliveryState interface {
	LoadSchedule() (DeliverySchedule, error)
	SaveSchedule(schedule DeliverySchedule) error
}

// TurnJournal keeps a bounded local history of reply attempts for diagnosis.
// Adapter: an owner-only file beside the watcher lock.
type TurnJournal interface {
	RecordTurn(record TurnRecord) error
}

// Clock supplies the current time so backoff can be tested without sleeping.
type Clock interface {
	Now() time.Time
}

// ProviderSessionGuard reports whether the provider thread a reply turn
// would resume is already open in another process, for example the user's
// interactive CLI or a turn that outlived its bridge. Two writers on one
// provider thread corrupt or fork its transcript, so a busy thread delays
// the turn instead. Adapters answer false when the conversation has no
// provider thread yet or the provider exposes no reliable open-session
// marker. Adapter: per-provider probes in internal/relay/providersession.
type ProviderSessionGuard interface {
	SessionOpenElsewhere(ctx context.Context, message Message) (bool, error)
}

// ReplyDeliveryPorts groups the driven adapters the core needs. Every field
// is required except the two working-session ports.
type ReplyDeliveryPorts struct {
	Inbox        RelayInbox
	Reachability RelayReachability
	Launcher     ReplyTurnLauncher
	State        DeliveryState
	Journal      TurnJournal
	Clock        Clock
	Sessions     ProviderSessionGuard
	// WorkingSessions is nil unless the user enabled replies from the
	// working session; nil keeps every turn fresh with no fallback notice.
	WorkingSessions WorkingSessions
	// Forker is nil when the provider cannot fork a session; with
	// WorkingSessions set, turns then fall back to fresh turns.
	Forker WorkingSessionForker
}
