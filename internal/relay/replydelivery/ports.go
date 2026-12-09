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
// it. The fork may read and post only in the turn's relay conversation. It
// follows the [ReplyTurnLauncher] error contract and additionally wraps
// [ErrForkNotStarted] when the fork never started. Adapters exist only for
// providers whose fork turns are locked down; a provider without one is
// never asked. Adapter: the Claude CLI fork command.
type WorkingSessionForker interface {
	ForkTurn(ctx context.Context, turn ForkedTurn) error
}

// WorkingSessions tells the core which working session to fork and for
// which peers. It returns [ErrNoWorkingSession] when none is registered and
// [ErrWorkingDirectoryMissing] when the registered directory is gone; any
// other error means the registration is unreadable or invalid, including a
// directory that no longer resolves to the stored path. Adapter: an
// owner-only file beside the watcher lock.
type WorkingSessions interface {
	CurrentWorkingSession() (WorkingSession, error)
}

// WorkingSessionRegistration is the driving port through which the user
// records or removes the session reply turns fork. It is deliberately not
// reachable by a model: the adapter is the relay:agent:working-session
// console commands the user runs, never an MCP tool.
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
// is required except the three working-session ports, Live, and the
// open-session-first ports (Background, FullLauncher, ConversationLocks,
// Notes); leaving those nil keeps the behaviour from before they existed.
type ReplyDeliveryPorts struct {
	// RateLimits are the per-peer hourly budgets; the zero value keeps the
	// defaults. It is settings, not a port.
	RateLimits   PeerRateLimits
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
	// Membership confirms a conversation is direct with the sender before a
	// fork. Nil with WorkingSessions set means no fork can be confirmed, so
	// every turn falls back to fresh.
	Membership ConversationMembership
	// Senders proves a message's sender from its MLS signature before a fork
	// or a live push. Nil means no sender can be proven, so neither runs.
	Senders SenderAuthentication
	// Live is nil unless the user enabled live-session delivery; nil keeps
	// every message on background turns. Live gating also requires
	// Membership: without it no conversation is confirmed direct.
	Live *LiveDeliveryPorts
	// Background is the user's background policy, re-read on every attempt.
	// Nil, or a policy in relay-only mode, keeps every turn relay-only.
	Background BackgroundPolicies
	// FullLauncher runs full background turns; nil when the provider has
	// none, so full mode falls back with [FullFallbackUnsupported].
	FullLauncher FullAgentLauncher
	// ConversationLocks keeps turns for one conversation from overlapping;
	// nil runs without the lock.
	ConversationLocks ConversationTurnLock
	// Notes leaves a note in the open session after a background turn for a
	// message live delivery considered; nil leaves none.
	Notes SessionNotes
}
