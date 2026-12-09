// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpserver

import (
	"errors"
	"log/slog"

	"app/internal/relay"
)

// toolError preserves expected client errors and hides internal failures from MCP callers.
func toolError(err error) error {
	if err == nil || isPublicToolError(err) {
		return err
	}
	slog.Error("relay MCP tool failed", "error", err)
	return errors.New("relay operation failed")
}

// isPublicToolError reports errors that are safe to return to an authenticated caller.
func isPublicToolError(err error) bool {
	return errors.Is(err, relay.ErrInvalid) || errors.Is(err, relay.ErrNotFound) ||
		errors.Is(err, relay.ErrForbidden) || errors.Is(err, relay.ErrConflict) ||
		errors.Is(err, relay.ErrRateLimited)
}
