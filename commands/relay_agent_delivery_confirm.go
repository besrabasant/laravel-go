// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"errors"
	"fmt"

	"go.laravel.com/console"

	"app/internal/relay/mcpproxy"
	"app/internal/relay/replydelivery"
)

// errDeliveryNeedsTerminal refuses a configuration without a terminal or
// --yes, such as an agent running the command through a shell tool.
var errDeliveryNeedsTerminal = errors.New("run relay:agent:delivery:configure in an interactive terminal to confirm it, or pass --yes from a script you control")

// errDeliveryDeclined reports a configuration the user did not confirm.
var errDeliveryDeclined = errors.New("delivery settings not changed")

// confirmDelivery asks the user on a terminal, or accepts --yes with a warning.
func confirmDelivery(ctx context.Context, c *console.Console, yes, interactive bool, question string) error {
	if yes {
		c.Warn("Configuring without confirmation (--yes). Never let an agent run this command with --yes.")
		return nil
	}
	if !interactive {
		return errDeliveryNeedsTerminal
	}
	approved, err := c.Confirm(ctx, question, false)
	if err != nil || !approved {
		return errors.Join(errDeliveryDeclined, err)
	}
	return nil
}

// deliveryQuestion states what the settings allow, in the user's terms.
func deliveryQuestion(settings mcpproxy.DeliverySettings) string {
	question := "Background turns stay relay-only."
	if settings.BackgroundMode == replydelivery.BackgroundModeFull {
		question = fmt.Sprintf("Let messages from peers %v start full agent turns in %s, with your normal tools?", settings.BackgroundPeers, settings.BackgroundDirectory)
	}
	if settings.AllowUnprotectedLive {
		question += fmt.Sprintf(" Let peers %v push into a Codex session that runs WITHOUT approvals?", settings.UnprotectedLivePeers)
	}
	if len(settings.WorkPeers) > 0 {
		question += fmt.Sprintf(" Let peers %v assign work that your open sessions carry out within your rules?", settings.WorkPeers)
	}
	return question + " Apply these settings?"
}
