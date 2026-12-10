// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"flag"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/date"

	"app/services"
)

// defaultSessionRetention keeps ended sessions and finished requests for
// thirty days, well past the fourteen days after which a silent session
// already drops out of listings.
const defaultSessionRetention = 30 * 24 * time.Hour

// RelaySessionPrune deletes sessions that were retired or not seen for the
// retention age, and answered, cancelled or expired session requests
// older than it. A session an unacknowledged message or a pending request
// still names is kept.
//
// Example: relay:sessions:prune --retention=720h
type RelaySessionPrune struct{ retention time.Duration }

// Name identifies the command.
func (*RelaySessionPrune) Name() string { return "relay:sessions:prune" }

// Description summarises the command.
func (*RelaySessionPrune) Description() string {
	return "Remove ended relay sessions and finished session requests past the retention period"
}

// Flags declares the retention age.
func (command *RelaySessionPrune) Flags(flags *flag.FlagSet) {
	flags.DurationVar(&command.retention, "retention", defaultSessionRetention, "Keep ended sessions and finished requests for this duration")
}

// Run prunes and reports the counts.
func (command *RelaySessionPrune) Run(ctx context.Context, c *console.Console) error {
	result, err := services.From(ctx).Relay.PruneSessions(ctx, command.retention, date.Now(ctx))
	if err != nil {
		return err
	}
	c.Successf("Removed %d ended relay sessions and %d finished session requests.", result.Sessions, result.Requests)
	return nil
}
