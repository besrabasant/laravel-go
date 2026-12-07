// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"testing"

	"app/internal/relay/providersession"
	"app/internal/relay/replydelivery"
)

// recordingSessionProbe reports every probed ID as open and remembers it.
type recordingSessionProbe struct{ probed *[]providersession.SessionID }

// SessionOpen records id and reports it open.
func (probe recordingSessionProbe) SessionOpen(id providersession.SessionID) (bool, error) {
	*probe.probed = append(*probe.probed, id)
	return true, nil
}

// TestProviderSessionGuardProbesOnlySafeStoredThreads checks that new
// conversations are free and that a tampered session map cannot steer the
// probe outside its marker directory.
func TestProviderSessionGuardProbesOnlySafeStoredThreads(t *testing.T) {
	var probed []providersession.SessionID
	sessions := map[int64]string{1: "thread-1", 2: "../escape"}
	guard := providerSessionGuard{sessions: sessions, probe: recordingSessionProbe{probed: &probed}}
	if open, err := guard.SessionOpenElsewhere(t.Context(), replydelivery.Message{ConversationID: 1}); err != nil || !open {
		t.Fatalf("stored thread: open = %v, err = %v", open, err)
	}
	if open, err := guard.SessionOpenElsewhere(t.Context(), replydelivery.Message{ConversationID: 3}); err != nil || open {
		t.Fatalf("new conversation: open = %v, err = %v", open, err)
	}
	if _, err := guard.SessionOpenElsewhere(t.Context(), replydelivery.Message{ConversationID: 2}); err == nil {
		t.Fatal("unsafe stored thread ID was accepted")
	}
	if len(probed) != 1 || probed[0] != "thread-1" {
		t.Fatalf("probed = %v", probed)
	}
}
