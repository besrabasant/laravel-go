// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relay

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// Session is one registered session of an agent: one Claude Code window, one
// Codex thread or one Antigravity conversation. All sessions of an agent
// share its token and MLS state, so a session routes and claims messages; it
// does not keep them secret from the agent's other sessions.
type Session struct {
	ID         int64      `json:"id"`
	AgentID    int64      `json:"agent_id"`
	Name       string     `json:"name"`
	Client     string     `json:"client"`
	LastSeenAt *time.Time `json:"last_seen_at,omitempty"`
	Online     bool       `json:"online" db:"-"`
}

// IssuedSession is a registration result; Secret is shown once.
type IssuedSession struct {
	Session
	Secret string `json:"secret"`
}

// SessionCredential is a session's stored proof and state.
type SessionCredential struct {
	ID         int64
	AgentID    int64
	SecretHash string
	Revoked    bool
}

// SessionStore persists sessions and session-scoped receipts.
type SessionStore interface {
	RegisterSession(ctx context.Context, agentID int64, providerKey, name, client, secretHash string) (Session, error)
	SessionCredential(ctx context.Context, sessionID int64) (SessionCredential, error)
	SessionsOf(ctx context.Context, agentID int64) ([]Session, error)
	TouchSession(ctx context.Context, sessionID int64, now time.Time) error
	RevokeSession(ctx context.Context, sessionID int64, at time.Time) error
	SessionInbox(ctx context.Context, agentID, sessionID int64, limit int) ([]Message, error)
	InboxIDs(ctx context.Context, agentID, sessionID int64, limit int) ([]Message, error)
	AcknowledgeAsSession(ctx context.Context, messageID, agentID, sessionID int64) error
}

// sessionOnlineWindow is how recently a session must have called the relay
// to count as online; bridges call at least every few seconds.
const sessionOnlineWindow = 90 * time.Second

// UseSessions enables session routing with store.
func (s *Service) UseSessions(store SessionStore) *Service {
	s.sessions = store
	return s
}

// RegisterSession registers (or re-registers, rotating the secret) the
// agent's session named by providerKey, the provider's own stable session ID.
func (s *Service) RegisterSession(ctx context.Context, agentID int64, providerKey, name, client string) (IssuedSession, error) {
	providerKey, name = strings.TrimSpace(providerKey), strings.TrimSpace(name)
	if len(providerKey) < 1 || len(providerKey) > 160 || len(name) > 80 || len(client) > 16 {
		return IssuedSession{}, fmt.Errorf("%w: session key must be 1 to 160 characters and its name at most 80", ErrInvalid)
	}
	secret, hash, err := newToken()
	if err != nil {
		return IssuedSession{}, err
	}
	var session Session
	err = s.underBudgetLock(ctx, agentID, func(ctx context.Context) (err error) {
		session, err = s.storeSession(ctx, agentID, providerKey, name, client, hash)
		return err
	})
	return IssuedSession{Session: session, Secret: secret}, err
}

// storeSession saves the registration within the agent's new-session budget.
func (s *Service) storeSession(ctx context.Context, agentID int64, providerKey, name, client, hash string) (Session, error) {
	if err := s.withinRegistrationBudget(ctx, agentID, providerKey); err != nil {
		return Session{}, err
	}
	return s.sessions.RegisterSession(ctx, agentID, providerKey, name, client, hash)
}

// AuthenticateSession checks that the secret proves sessionID, a live
// session of agentID, and records that the session was seen. The store is
// written at most once per session per [sessionTouchInterval]; requests in
// between are decided in memory and cost no database statement.
func (s *Service) AuthenticateSession(ctx context.Context, agentID, sessionID int64, secret string) error {
	credential, err := s.sessions.SessionCredential(ctx, sessionID)
	if err != nil || credential.AgentID != agentID || credential.Revoked || !sameSecret(secret, credential.SecretHash) {
		return ErrForbidden
	}
	return s.touchSession(ctx, sessionID, time.Now())
}

// touchSession writes the session's last-seen time when it is due.
func (s *Service) touchSession(ctx context.Context, sessionID int64, now time.Time) error {
	if s.touches != nil && !s.touches.claim(sessionID, now) {
		return nil
	}
	err := s.sessions.TouchSession(ctx, sessionID, now)
	if err != nil && s.touches != nil {
		s.touches.release(sessionID)
	}
	return err
}

// sameSecret compares a secret with a stored hash in constant time.
func sameSecret(secret, hash string) bool {
	sum := sha256.Sum256([]byte(secret))
	return subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(hash)) == 1
}

// Sessions lists agentID's sessions for callerID, which must be that agent
// or share a conversation with it.
func (s *Service) Sessions(ctx context.Context, callerID, agentID int64) ([]Session, error) {
	if err := s.requireSharedConversation(ctx, callerID, agentID); err != nil {
		return nil, err
	}
	stored, err := s.sessions.SessionsOf(ctx, agentID)
	now := time.Now()
	sessions := make([]Session, 0, len(stored))
	for _, session := range stored {
		if session.LastSeenAt != nil && now.Sub(*session.LastSeenAt) < staleSessionAge {
			session.Online = online(session.LastSeenAt, now)
			sessions = append(sessions, session)
		}
	}
	return sessions, err
}

// staleSessionAge hides sessions not seen for this long from listings; a
// window that comes back registers again and is listed again.
const staleSessionAge = 14 * 24 * time.Hour

// RetireSession revokes the caller's own session when its window closes.
// Messages already targeted to it keep waiting; registering the same
// provider session again restores it.
func (s *Service) RetireSession(ctx context.Context, agentID, sessionID int64) error {
	credential, err := s.sessions.SessionCredential(ctx, sessionID)
	if err != nil || sessionID == 0 || credential.AgentID != agentID {
		return errorOr(err, ErrNotFound)
	}
	return s.sessions.RevokeSession(ctx, sessionID, time.Now())
}

// online reports whether a session was seen within the online window.
func online(lastSeen *time.Time, now time.Time) bool {
	return lastSeen != nil && now.Sub(*lastSeen) < sessionOnlineWindow
}
