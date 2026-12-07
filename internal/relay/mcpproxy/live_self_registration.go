// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"log/slog"
	"time"

	"app/internal/relay/replydelivery"
)

// selfRegistrationAttempts and selfRegistrationRetryDelay give the provider
// time to publish the session after it starts the bridge: Claude writes its
// registry entry, Codex loads the thread.
const (
	selfRegistrationAttempts   = 6
	selfRegistrationRetryDelay = 5 * time.Second
)

// selfRegistrationPresenceInterval is how often a bridge with a presence
// check re-checks that its session is open.
const selfRegistrationPresenceInterval = 15 * time.Second

// liveTargetLocator finds the open session this bridge serves and returns a
// registration holding only its provider target. Adapters:
// [claudeParentSession] and [codexServedThread].
type liveTargetLocator interface {
	LocateOwnSession(ctx context.Context) (LiveSessionRegistration, error)
}

// liveRegistrationStore is the part of [LiveSessionFile] that
// self-registration uses.
type liveRegistrationStore interface {
	RegisterOwnLiveSession(own LiveSessionRegistration) error
	WithdrawOwnLiveSession(own LiveSessionRegistration) error
	RestoreOwnLiveSession(own LiveSessionRegistration) error
	ClearOwnLiveSession(own LiveSessionRegistration) error
}

// liveSessionPresence reports whether a person still has the registered
// session open. Adapter: [codexWindowPresence]. Claude needs none: its
// bridge exits with the Claude process.
type liveSessionPresence interface {
	Present(own LiveSessionRegistration) (bool, error)
}

// liveSelfRegistration registers the bridge's own session for live delivery
// when the bridge starts, with the peers from the bridge's own arguments
// (never from a model or a tool), and clears it when the bridge stops if it
// is still the one it wrote (matched by id). It never replaces a manual
// registration, and a later registration by another bridge or by the user is
// left alone. With a presence check it also marks the registration
// withdrawn while no one has the session open, and re-activates it when the
// session is open again, unless the user cleared it or another registration
// replaced it.
type liveSelfRegistration struct {
	id         LiveRegistrationID
	locate     liveTargetLocator
	store      liveRegistrationStore
	peers      replydelivery.PeerAllowlist
	now        func() time.Time
	attempts   int
	retryDelay time.Duration
	presence   liveSessionPresence
	interval   time.Duration
}

// run registers, follows the session's presence until ctx ends, then clears
// its own registration.
func (registration liveSelfRegistration) run(ctx context.Context) {
	own, err := registration.register(ctx)
	if err != nil {
		slog.Warn("register this session for live delivery", "error", err)
		return
	}
	registration.follow(ctx, own)
	if err := registration.store.ClearOwnLiveSession(own); err != nil {
		slog.Warn("clear this session's live registration", "error", err)
	}
}

// register locates the session, retrying while the provider publishes it,
// and stores the registration.
func (registration liveSelfRegistration) register(ctx context.Context) (LiveSessionRegistration, error) {
	for attempt := 1; ; attempt++ {
		own, err := registration.locate.LocateOwnSession(ctx)
		if err == nil {
			own.AllowedPeers, own.RegisteredAt, own.ID = registration.peers, registration.now(), registration.id
			return own, registration.store.RegisterOwnLiveSession(own)
		}
		if attempt >= registration.attempts || !waitFor(ctx, registration.retryDelay) {
			return LiveSessionRegistration{}, err
		}
	}
}

// follow checks presence every interval until ctx ends; without a presence
// check it only waits.
func (registration liveSelfRegistration) follow(ctx context.Context, own LiveSessionRegistration) {
	if registration.presence == nil {
		<-ctx.Done()
		return
	}
	for {
		registration.applyPresence(own)
		if !waitFor(ctx, registration.interval) {
			return
		}
	}
}

// applyPresence marks the registration withdrawn while the session is not
// open and re-activates it once it is; a failed check changes nothing.
func (registration liveSelfRegistration) applyPresence(own LiveSessionRegistration) {
	present, err := registration.presence.Present(own)
	switch {
	case err != nil:
		slog.Warn("check whether this session is open", "error", err)
	case present:
		err = registration.store.RestoreOwnLiveSession(own)
	default:
		err = registration.store.WithdrawOwnLiveSession(own)
	}
	if err != nil {
		slog.Warn("update this session's live registration", "error", err)
	}
}

// waitFor sleeps for delay and reports false when ctx ended first.
func waitFor(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
