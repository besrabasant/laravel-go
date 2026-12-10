// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"errors"
	"flag"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/date"

	"app/internal/relay"
	"app/services"
)

// RelayMessagePurge previews, and with --force deletes, relay messages
// older than a cutoff. The cutoff is --before (an RFC3339 time) or
// --retention (an age, for scheduled runs). --delivered-only keeps every
// message that still has an unacknowledged receipt.
//
// Example: relay:messages:purge --retention=720h --delivered-only --force
type RelayMessagePurge struct {
	before        string
	retention     time.Duration
	deliveredOnly bool
	force         bool
}

// Name identifies the command.
func (*RelayMessagePurge) Name() string { return "relay:messages:purge" }

// Description summarises the command.
func (*RelayMessagePurge) Description() string {
	return "Preview or purge relay messages created before a timestamp or retention age"
}

// Flags declares the cutoff, scope and confirmation flags.
func (command *RelayMessagePurge) Flags(flags *flag.FlagSet) {
	flags.StringVar(&command.before, "before", "", "RFC3339 cutoff timestamp")
	flags.DurationVar(&command.retention, "retention", 0, "Purge messages older than this age instead of --before, such as 720h")
	flags.BoolVar(&command.deliveredOnly, "delivered-only", false, "Keep every message any recipient has not acknowledged yet")
	flags.BoolVar(&command.force, "force", false, "Delete matching messages after previewing the count")
}

// Run previews the matching messages, or deletes them with --force.
func (command *RelayMessagePurge) Run(ctx context.Context, c *console.Console) error {
	cutoff, err := command.cutoff(date.Now(ctx))
	if err != nil {
		return err
	}
	relayService := services.From(ctx).Relay
	if !command.force {
		return command.preview(ctx, c, relayService, cutoff)
	}
	deleted, err := command.purge(ctx, relayService, cutoff)
	if err == nil {
		c.Successf("Purged %d relay messages.", deleted)
	}
	return err
}

// cutoff resolves --before or --retention against now.
func (command *RelayMessagePurge) cutoff(now time.Time) (time.Time, error) {
	if (command.before == "") == (command.retention <= 0) {
		return time.Time{}, errors.New("a cutoff is required: pass either --before or a positive --retention")
	}
	if command.retention > 0 {
		return now.Add(-command.retention), nil
	}
	cutoff, err := time.Parse(time.RFC3339, command.before)
	if err != nil {
		return time.Time{}, errors.New("--before must be an RFC3339 timestamp, such as 2025-01-01T00:00:00Z")
	}
	if !cutoff.Before(now) {
		return time.Time{}, errors.New("--before must be earlier than the current time")
	}
	return cutoff, nil
}

// preview prints how many messages a forced run would delete.
func (command *RelayMessagePurge) preview(ctx context.Context, c *console.Console, service *relay.Service, cutoff time.Time) error {
	count, err := command.count(ctx, service, cutoff)
	if err == nil {
		c.Linef("Messages matched: %d. No deletion occurred; pass --force to delete them.", count)
	}
	return err
}

// count counts the messages the purge would delete.
func (command *RelayMessagePurge) count(ctx context.Context, service *relay.Service, cutoff time.Time) (int64, error) {
	if command.deliveredOnly {
		return service.DeliveredMessagesBefore(ctx, cutoff)
	}
	return service.MessagesBefore(ctx, cutoff)
}

// purge deletes the matching messages.
func (command *RelayMessagePurge) purge(ctx context.Context, service *relay.Service, cutoff time.Time) (int64, error) {
	if command.deliveredOnly {
		return service.PurgeDeliveredMessagesBefore(ctx, cutoff)
	}
	return service.PurgeMessagesBefore(ctx, cutoff)
}
