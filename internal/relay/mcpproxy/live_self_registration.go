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
	ClearOwnLiveSession(own LiveSessionRegistration) error
}

// liveSelfRegistration registers the bridge's own session for live delivery
// when the bridge starts, with the peers from the bridge's own arguments
// (never from a model or a tool), and clears it when the bridge stops if it
// is still the one it wrote (matched by id). It never replaces a manual
// registration, and a later registration by another bridge or by the user is
// left alone.
type liveSelfRegistration struct {
	id         LiveRegistrationID
	locate     liveTargetLocator
	store      liveRegistrationStore
	peers      replydelivery.PeerAllowlist
	now        func() time.Time
	attempts   int
	retryDelay time.Duration
}

// run registers, waits for ctx to end, then clears its own registration.
func (registration liveSelfRegistration) run(ctx context.Context) {
	own, err := registration.register(ctx)
	if err != nil {
		slog.Warn("register this session for live delivery", "error", err)
		return
	}
	<-ctx.Done()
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
