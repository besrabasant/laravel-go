// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"testing"

	"app/internal/relay/providersession"
	"app/internal/relay/replydelivery"
)

// TestSessionGuardNeverProbesTheWorkingSession keeps forks free while the
// user's live session holds the registered working session: the guard only
// probes the conversation's own stored thread, and fork IDs are never
// stored, so a conversation answered only by forks is never reported busy.
func TestSessionGuardNeverProbesTheWorkingSession(t *testing.T) {
	var probed []providersession.SessionID
	guard := providerSessionGuard{sessions: map[int64]string{}, probe: recordingSessionProbe{probed: &probed}}
	message := replydelivery.Message{ID: 41, ConversationID: 9, Sender: 12}
	if open, err := guard.SessionOpenElsewhere(t.Context(), message); err != nil || open || len(probed) != 0 {
		t.Fatalf("open = %v, err = %v, probed = %v", open, err, probed)
	}
}
