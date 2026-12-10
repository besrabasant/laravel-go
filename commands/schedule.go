// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"

	"go.laravel.com/schedule"
)

// Schedule registers the relay's maintenance tasks. Retention runs daily:
// messages every recipient acknowledged are purged after thirty days
// (unacknowledged ones are never purged automatically), and ended sessions
// and finished session requests are pruned after thirty days.
func Schedule(ctx context.Context, s *schedule.Schedule) {
	s.Command("inspire").Hourly()
	s.Command("relay:enrollment:prune --retention=24h").Hourly()
	s.Command("relay:key-packages:prune --retention=24h").Hourly()
	s.Command("relay:messages:purge --retention=720h --delivered-only --force").Daily()
	s.Command("relay:sessions:prune --retention=720h").Daily()
}
