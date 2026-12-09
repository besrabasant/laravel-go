// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpserver

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"app/internal/relay"
)

// SessionHeader carries a bridge's session proof, "<session-id>:<secret>",
// next to the agent's bearer token. A request without it acts for the agent
// as a whole and never sees messages targeted to one of its sessions.
const SessionHeader = "X-Relay-Session"

// sessionContextKey identifies the proven session in a request context.
type sessionContextKey struct{}

// withSession checks the optional session header for agentID and returns
// the context carrying the proven session. A malformed or unproven header
// is refused rather than ignored.
func (h *handler) withSession(r *http.Request, agentID int64) (context.Context, error) {
	header := strings.TrimSpace(r.Header.Get(SessionHeader))
	if header == "" {
		return r.Context(), nil
	}
	rawID, secret, found := strings.Cut(header, ":")
	sessionID, err := strconv.ParseInt(rawID, 10, 64)
	if !found || err != nil || sessionID <= 0 {
		return nil, relay.ErrForbidden
	}
	if err := h.relay.AuthenticateSession(r.Context(), agentID, sessionID, secret); err != nil {
		return nil, err
	}
	return context.WithValue(r.Context(), sessionContextKey{}, sessionID), nil
}

// sessionID returns the proven session, or 0 for an agent-level request.
func sessionID(ctx context.Context) int64 {
	id, _ := ctx.Value(sessionContextKey{}).(int64)
	return id
}
