// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpserver

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"app/internal/relay"
)

// agentContextKey identifies the authenticated agent value in a request context.
type agentContextKey struct{}

// authenticate validates the request bearer token and resolves its agent identity.
func (h *handler) authenticate(r *http.Request) (relay.Agent, error) {
	secret, ok := bearerToken(r.Header.Get("Authorization"))
	if !ok {
		return relay.Agent{}, relay.ErrForbidden
	}
	return h.relay.Authenticate(r.Context(), secret)
}

// writeAuthenticationError maps invalid credentials and relay failures to HTTP responses.
func writeAuthenticationError(w http.ResponseWriter, r *http.Request, err error) {
	if !errors.Is(err, relay.ErrForbidden) {
		slog.ErrorContext(r.Context(), "relay authentication failed", "error", err)
		http.Error(w, "relay unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("WWW-Authenticate", "Bearer")
	http.Error(w, "unauthorized", http.StatusUnauthorized)
}

// bearerToken extracts a non-empty bearer credential from an Authorization header.
func bearerToken(header string) (string, bool) {
	const prefix = "Bearer "
	header = strings.TrimSpace(header)
	if len(header) < len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return "", false
	}
	secret := strings.TrimSpace(header[len(prefix):])
	return secret, secret != ""
}

// agentID returns the positive agent ID attached by handler authentication.
func agentID(ctx context.Context) (int64, error) {
	id, ok := ctx.Value(agentContextKey{}).(int64)
	if !ok || id <= 0 {
		return 0, relay.ErrForbidden
	}
	return id, nil
}
