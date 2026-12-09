// SPDX-License-Identifier: MIT
// Version: 1.0.0

package sqlstore

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/internal/relay"
)

// touchInterval throttles last-seen writes to one per session per interval.
const touchInterval = 30 * time.Second

// sessionRow is one relay_sessions row as the store reads it.
type sessionRow struct {
	ID         int64
	AgentID    int64
	Name       string
	Client     string
	SecretHash string
	LastSeenAt *time.Time
	RevokedAt  *time.Time
}

// RegisterSession upserts the agent's session for providerKey, rotating its
// secret and clearing any revocation.
func (*Store) RegisterSession(ctx context.Context, agentID int64, providerKey, name, client, secretHash string) (relay.Session, error) {
	now := date.Now(ctx)
	values := db.Values{"name": name, "client": client, "secret_hash": secretHash, "revoked_at": nil, "last_seen_at": now, "updated_at": now}
	updated, err := db.Table("relay_sessions").WhereEq("agent_id", agentID).WhereEq("provider_key", providerKey).Update(ctx, values)
	if err != nil {
		return relay.Session{}, fmt.Errorf("register relay session: %w", err)
	}
	if updated == 0 {
		values["agent_id"], values["provider_key"], values["created_at"] = agentID, providerKey, now
		if _, err := db.Table("relay_sessions").InsertGetID(ctx, values); err != nil {
			return relay.Session{}, fmt.Errorf("register relay session: %w", err)
		}
	}
	row, err := db.Table("relay_sessions").WhereEq("agent_id", agentID).WhereEq("provider_key", providerKey).First[sessionRow](ctx)
	return row.session(), mapNotFound(err)
}

// SessionCredential reads one session's proof and state.
func (*Store) SessionCredential(ctx context.Context, sessionID int64) (relay.SessionCredential, error) {
	row, err := db.Table("relay_sessions").WhereEq("id", sessionID).First[sessionRow](ctx)
	if err != nil {
		return relay.SessionCredential{}, mapNotFound(err)
	}
	return relay.SessionCredential{ID: row.ID, AgentID: row.AgentID, SecretHash: row.SecretHash, Revoked: row.RevokedAt != nil}, nil
}

// SessionsOf lists an agent's live sessions, most recently seen first.
func (*Store) SessionsOf(ctx context.Context, agentID int64) ([]relay.Session, error) {
	rows, err := db.Table("relay_sessions").WhereEq("agent_id", agentID).WhereNull("revoked_at").OrderByDesc("last_seen_at").Get[sessionRow](ctx)
	if err != nil {
		return nil, fmt.Errorf("list relay sessions: %w", err)
	}
	sessions := make([]relay.Session, len(rows))
	for index, row := range rows {
		sessions[index] = row.session()
	}
	return sessions, nil
}

// TouchSession records that the session called the relay, at most once
// per touch interval.
func (*Store) TouchSession(ctx context.Context, sessionID int64, now time.Time) error {
	_, err := db.Table("relay_sessions").WhereEq("id", sessionID).
		WhereRaw("(last_seen_at IS NULL OR last_seen_at < ?)", now.Add(-touchInterval)).
		Update(ctx, db.Values{"last_seen_at": now})
	return err
}

// session converts a row without its secret.
func (row sessionRow) session() relay.Session {
	return relay.Session{ID: row.ID, AgentID: row.AgentID, Name: row.Name, Client: row.Client, LastSeenAt: row.LastSeenAt}
}

// RevokeSession marks one session revoked.
func (*Store) RevokeSession(ctx context.Context, sessionID int64, at time.Time) error {
	_, err := db.Table("relay_sessions").WhereEq("id", sessionID).Update(ctx, db.Values{"revoked_at": at, "updated_at": at})
	if err != nil {
		return fmt.Errorf("revoke relay session: %w", err)
	}
	return nil
}
