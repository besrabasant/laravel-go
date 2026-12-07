// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"errors"
	"os/exec"

	"app/internal/relay/replydelivery"
)

// providerTurnLauncher is the [replydelivery.ReplyTurnLauncher] adapter over
// the provider CLI runner. It keeps the runner's behaviour unchanged: one
// persistent provider session per relay conversation, resumed in that
// conversation's private workspace, with output parsed only for session IDs.
type providerTurnLauncher struct {
	bridge autonomousBridge
}

// newProviderTurnLauncher runs turns with the bridge's enrolled provider CLI.
func newProviderTurnLauncher(bridge autonomousBridge) providerTurnLauncher {
	return providerTurnLauncher{bridge: bridge}
}

// LaunchTurn runs one turn for the message and returns when it ends. Errors
// keep the runner's wrapping, so the core can read timeouts, missing session
// IDs, and exit statuses; a missing CLI is tagged explicitly.
func (launcher providerTurnLauncher) LaunchTurn(ctx context.Context, message replydelivery.Message) error {
	err := wakeAgentRuntime(ctx, launcher.bridge, autonomousMessage{ID: int64(message.ID), ConversationID: int64(message.ConversationID)})
	return classifyProviderTurnError(err)
}

// classifyProviderTurnError tags failures the core cannot recognise without
// importing process packages.
func classifyProviderTurnError(err error) error {
	if errors.Is(err, exec.ErrNotFound) {
		return replydelivery.NewTurnFailure(replydelivery.FailureProviderNotFound, err)
	}
	return err
}
