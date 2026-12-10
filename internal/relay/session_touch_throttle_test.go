// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relay

import (
	"context"
	"errors"
	"testing"
	"time"
)

// touchCountingStore is a SessionStore that accepts one session's secret
// and counts last-seen writes; failTouch makes each write fail.
type touchCountingStore struct {
	SessionStore
	touches   int
	failTouch bool
}

// SessionCredential returns session 7 of agent 1 with secret "s".
func (store *touchCountingStore) SessionCredential(context.Context, int64) (SessionCredential, error) {
	return SessionCredential{ID: 7, AgentID: 1, SecretHash: hashSecret("s")}, nil
}

// TouchSession counts the write, or fails it.
func (store *touchCountingStore) TouchSession(context.Context, int64, time.Time) error {
	store.touches++
	if store.failTouch {
		return errors.New("database unavailable")
	}
	return nil
}

func TestAuthenticatedRequestsTouchTheStoreOncePerInterval(t *testing.T) {
	store := &touchCountingStore{}
	service := NewRelayService(nil, nil, nil, nil, nil, nil).UseSessions(store)
	for range 5 {
		if err := service.AuthenticateSession(context.Background(), 1, 7, "s"); err != nil {
			t.Fatal(err)
		}
	}
	if store.touches != 1 {
		t.Fatalf("touches = %d, want 1", store.touches)
	}
}

func TestATouchIsDueAgainAfterTheInterval(t *testing.T) {
	throttle := newSessionTouchThrottle(30 * time.Second)
	start := time.Unix(1000, 0)
	got := []bool{throttle.claim(7, start), throttle.claim(7, start.Add(29*time.Second)), throttle.claim(7, start.Add(30*time.Second)), throttle.claim(8, start)}
	want := []bool{true, false, true, true}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("claims = %v, want %v", got, want)
		}
	}
}

func TestAFailedTouchIsTriedOnTheNextRequest(t *testing.T) {
	store := &touchCountingStore{failTouch: true}
	service := NewRelayService(nil, nil, nil, nil, nil, nil).UseSessions(store)
	for range 2 {
		if err := service.AuthenticateSession(context.Background(), 1, 7, "s"); err == nil {
			t.Fatal("a failed touch was not reported")
		}
	}
	if store.touches != 2 {
		t.Fatalf("touches = %d, want 2", store.touches)
	}
}

func TestWrongSecretsNeverTouch(t *testing.T) {
	store := &touchCountingStore{}
	service := NewRelayService(nil, nil, nil, nil, nil, nil).UseSessions(store)
	if err := service.AuthenticateSession(context.Background(), 1, 7, "wrong"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("err = %v, want ErrForbidden", err)
	}
	if store.touches != 0 {
		t.Fatalf("touches = %d, want 0", store.touches)
	}
}
