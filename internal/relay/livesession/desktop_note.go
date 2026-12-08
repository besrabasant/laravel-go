// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"context"
	"fmt"
)

// DesktopNoteNotifier shows a relay session note as a desktop notification.
// The text is relay-generated and holds no message content.
type DesktopNoteNotifier struct {
	runner CommandRunner
}

// NewDesktopNoteNotifier shows notes through runner (notify-send).
func NewDesktopNoteNotifier(runner CommandRunner) DesktopNoteNotifier {
	return DesktopNoteNotifier{runner: runner}
}

// SendNote shows the note.
func (notifier DesktopNoteNotifier) SendNote(ctx context.Context, text string) error {
	if err := notifier.runner.Run(ctx, "notify-send", "--app-name=Agent Relay", "Agent Relay background reply", text); err != nil {
		return fmt.Errorf("show desktop note: %w", err)
	}
	return nil
}
