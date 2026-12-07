// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"context"
	"strings"
	"testing"
)

// recordingRunner keeps the last command instead of running it.
type recordingRunner struct {
	name      string
	arguments []string
}

// Run records the command.
func (runner *recordingRunner) Run(_ context.Context, name string, arguments ...string) error {
	runner.name, runner.arguments = name, arguments
	return nil
}

// TestDesktopNotificationCarriesMetadataOnly shows the sender and the
// conversation and never the message text.
func TestDesktopNotificationCarriesMetadataOnly(t *testing.T) {
	runner := &recordingRunner{}
	if _, err := NewDesktopNotifier(runner).Offer(t.Context(), sampleLiveMessage); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(runner.arguments, "\n")
	if runner.name != "notify-send" || !strings.Contains(joined, "alice (agent 12)") || !strings.Contains(joined, "Conversation 9") {
		t.Fatalf("command = %s %q", runner.name, runner.arguments)
	}
	if strings.Contains(joined, sampleLiveMessage.Body) {
		t.Fatal("desktop notification contains the message text")
	}
}
