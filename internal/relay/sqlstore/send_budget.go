// SPDX-License-Identifier: MIT
// Version: 1.0.0

package sqlstore

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/db"

	"app/internal/relay"
)

// SentBefore reports whether the agent stored a message with key already.
func (*Store) SentBefore(ctx context.Context, agentID int64, key string) (bool, error) {
	_, err := findIdempotentMessage(ctx, agentID, key)
	if errors.Is(err, relay.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// SentSince counts the origin's messages created at or after since: the
// session's when it has one, else the agent's sends without a session.
func (*Store) SentSince(ctx context.Context, origin relay.SendOrigin, since time.Time) (int, error) {
	query := db.Table("relay_messages").WhereEq("sender_id", origin.AgentID).Where("created_at", ">=", since)
	if origin.SessionID != nil {
		return query.WhereEq("sender_session_id", *origin.SessionID).Count(ctx)
	}
	return query.WhereNull("sender_session_id").Count(ctx)
}

// AgentSentSince counts all of the agent's messages created at or after since.
func (*Store) AgentSentSince(ctx context.Context, agentID int64, since time.Time) (int, error) {
	return db.Table("relay_messages").WhereEq("sender_id", agentID).Where("created_at", ">=", since).Count(ctx)
}

var _ relay.SendBudgetStore = (*Store)(nil)
