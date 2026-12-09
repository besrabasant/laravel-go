// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"time"
)

// locateConfirmed reads with one locator until it names the session,
// waiting delay between reads, up to attempts reads. A locator that must
// see the same session twice (Codex) needs more than one read on the same
// locator, so callers never build a new one per read.
func locateConfirmed(ctx context.Context, locator liveTargetLocator, attempts int, delay time.Duration) (LiveSessionRegistration, error) {
	for attempt := 1; ; attempt++ {
		own, err := locator.LocateOwnSession(ctx)
		if err == nil || attempt >= attempts || !waitFor(ctx, delay) {
			return own, err
		}
	}
}
