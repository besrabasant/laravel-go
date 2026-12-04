package commands

import (
	"context"

	"go.laravel.com/schedule"
)

func Schedule(ctx context.Context, s *schedule.Schedule) {
	s.Command("inspire").Hourly()
	s.Command("relay:enrollment:prune --retention=24h").Hourly()
	s.Command("relay:key-packages:prune --retention=24h").Hourly()
}
