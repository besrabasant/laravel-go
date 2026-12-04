package commands

import (
	"context"
	"flag"
	"time"

	"go.laravel.com/console"

	"app/services"
)

type RelayKeyPackagePrune struct{ retention time.Duration }

func (*RelayKeyPackagePrune) Name() string { return "relay:key-packages:prune" }
func (*RelayKeyPackagePrune) Description() string {
	return "Remove expired MLS KeyPackages past the retention period"
}
func (command *RelayKeyPackagePrune) Flags(flags *flag.FlagSet) {
	flags.DurationVar(&command.retention, "retention", 24*time.Hour, "Keep expired KeyPackages for this duration")
}
func (command *RelayKeyPackagePrune) Run(ctx context.Context, c *console.Console) error {
	deleted, err := services.From(ctx).Relay.PruneKeyPackages(ctx, command.retention)
	if err != nil {
		return err
	}
	c.Successf("Removed %d expired MLS KeyPackages.", deleted)
	return nil
}
