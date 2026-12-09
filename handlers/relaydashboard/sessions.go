// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relaydashboard

import (
	"context"
	"time"

	"go.laravel.com/db"
)

const (
	sessionOnlineWindow = 90 * time.Second
	sessionVisibleAge   = 14 * 24 * time.Hour
)

// Session is a provider window or thread registered with the relay.
type Session struct {
	ID         int64      `json:"id"`
	AgentID    int64      `json:"agentId"`
	Agent      string     `json:"agent"`
	Name       string     `json:"name"`
	Client     string     `json:"client"`
	LastSeenAt *time.Time `json:"lastSeenAt,omitempty"`
	Online     bool       `json:"online"`
}

type sessionRow struct {
	ID         int64      `db:"id"`
	AgentID    int64      `db:"agent_id"`
	Agent      string     `db:"agent"`
	Name       string     `db:"name"`
	Client     string     `db:"client"`
	LastSeenAt *time.Time `db:"last_seen_at"`
}

// loadSessions returns recently active provider sessions with relay-compatible presence.
func loadSessions(ctx context.Context, now time.Time) ([]Session, error) {
	rows, err := db.Table("relay_sessions").
		Join("relay_agents", "relay_agents.id", "=", "relay_sessions.agent_id").
		Select("relay_sessions.id", "relay_sessions.agent_id", "relay_agents.name as agent", "relay_sessions.name", "relay_sessions.client", "relay_sessions.last_seen_at").
		WhereNull("relay_sessions.revoked_at").
		WhereRaw("(relay_sessions.last_seen_at IS NULL OR relay_sessions.last_seen_at >= ?)", now.Add(-sessionVisibleAge)).
		OrderByDesc("relay_sessions.last_seen_at").Get[sessionRow](ctx)
	if err != nil {
		return nil, err
	}
	sessions := make([]Session, 0, len(rows))
	for _, row := range rows {
		sessions = append(sessions, Session{ID: row.ID, AgentID: row.AgentID, Agent: row.Agent, Name: row.Name,
			Client: row.Client, LastSeenAt: row.LastSeenAt, Online: sessionOnline(row.LastSeenAt, now)})
	}
	return sessions, nil
}

func sessionOnline(lastSeen *time.Time, now time.Time) bool {
	return lastSeen != nil && now.Sub(*lastSeen) < sessionOnlineWindow
}
