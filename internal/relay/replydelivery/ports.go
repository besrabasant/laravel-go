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

// ReplyTurnLauncher runs one background provider turn for a message and
// returns when the turn ends. A nil error means the process exited cleanly,
// not that the message was handled; the core checks the inbox for that.
// Adapters wrap [ErrTurnTimedOut] when the turn exceeds its own time limit,
// wrap [ErrSessionNotRecorded] when a clean run reported no resumable
// session, and may tag other errors with [NewTurnFailure]. Adapter: the
// provider CLI runner, with Claude, Codex, and Antigravity argument builders.
type ReplyTurnLauncher interface {
	LaunchTurn(ctx context.Context, message Message) error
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
// is required.
type ReplyDeliveryPorts struct {
	Inbox        RelayInbox
	Reachability RelayReachability
	Launcher     ReplyTurnLauncher
	State        DeliveryState
	Journal      TurnJournal
	Clock        Clock
	Sessions     ProviderSessionGuard
}
