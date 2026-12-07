// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"context"
	"fmt"
	"os/exec"

	"app/internal/relay/replydelivery"
)

// CommandRunner runs one local program with arguments and no shell.
// Adapter: [ExecCommandRunner].
type CommandRunner interface {
	Run(ctx context.Context, name string, arguments ...string) error
}

// ExecCommandRunner runs programs with os/exec.
type ExecCommandRunner struct{}

// Run starts the program directly (never through a shell) and waits for it.
func (ExecCommandRunner) Run(ctx context.Context, name string, arguments ...string) error {
	return exec.CommandContext(ctx, name, arguments...).Run()
}

// DesktopNotifier shows a desktop notification with `notify-send`. It
// carries metadata only, the sender and the conversation, never the message
// text, because notifications are visible on screen and may be logged by
// the desktop. It is the only live signal for Antigravity, which has no
// supported way to receive a push; there the user acts on it by asking the
// session to read its inbox. A shown notification counts as offered.
type DesktopNotifier struct {
	runner CommandRunner
}

// NewDesktopNotifier shows notifications through runner.
func NewDesktopNotifier(runner CommandRunner) DesktopNotifier {
	return DesktopNotifier{runner: runner}
}

// Offer shows the notification; a missing notify-send is an error.
//
// Example command:
//
//	notify-send --app-name=Agent Relay "Relay message from alice (agent 12)" "Conversation 9. Ask your agent to read its relay inbox."
func (notifier DesktopNotifier) Offer(ctx context.Context, message replydelivery.LiveMessage) (replydelivery.LiveOffer, error) {
	summary := "Relay message from " + senderLabel(message)
	body := fmt.Sprintf("Conversation %d. Ask your agent to read its relay inbox.", message.Message.ConversationID)
	if err := notifier.runner.Run(ctx, "notify-send", "--app-name=Agent Relay", summary, body); err != nil {
		return replydelivery.LiveDeclined, fmt.Errorf("show desktop notification: %w", err)
	}
	return replydelivery.LiveOffered, nil
}
