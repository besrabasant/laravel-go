package commands

import (
	"context"
	"errors"
	"flag"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/date"

	"app/services"
)

type RelayMessagePurge struct {
	before string
	force  bool
}

func (*RelayMessagePurge) Name() string { return "relay:messages:purge" }

func (*RelayMessagePurge) Description() string {
	return "Preview or purge relay messages created before a timestamp"
}

func (command *RelayMessagePurge) Flags(flags *flag.FlagSet) {
	flags.StringVar(&command.before, "before", "", "RFC3339 cutoff timestamp")
	flags.BoolVar(&command.force, "force", false, "Delete matching messages after previewing the count")
}

func (command *RelayMessagePurge) Run(ctx context.Context, c *console.Console) error {
	if command.before == "" {
		return errors.New("a cutoff timestamp is required with --before")
	}

	cutoff, err := time.Parse(time.RFC3339, command.before)
	if err != nil {
		return errors.New("--before must be an RFC3339 timestamp, such as 2025-01-01T00:00:00Z")
	}
	if !cutoff.Before(date.Now(ctx)) {
		return errors.New("--before must be earlier than the current time")
	}

	relayService := services.From(ctx).Relay
	count, err := relayService.MessagesBefore(ctx, cutoff)
	if err != nil {
		return err
	}
	if !command.force {
		c.Linef("Messages matched: %d. No deletion occurred; pass --force to delete them.", count)
		return nil
	}

	deleted, err := relayService.PurgeMessagesBefore(ctx, cutoff)
	if err != nil {
		return err
	}
	c.Successf("Purged %d relay messages.", deleted)
	return nil
}
