// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"strings"
	"testing"

	"app/internal/relay/replydelivery"
)

// assignedMessage is a pushed message from a sender the user trusts to assign work.
func assignedMessage() replydelivery.LiveMessage {
	return replydelivery.LiveMessage{Message: replydelivery.Message{ID: 41, ConversationID: 9, Sender: 1}, AssignsWork: true}
}

// TestPushNoticeAssignsWorkOnlyForTrustedSenders asks the session to carry
// out a work peer's request, keeps the cautious choice for anyone else, and
// never lets either replace the untrusted-input warning.
func TestPushNoticeAssignsWorkOnlyForTrustedSenders(t *testing.T) {
	assigned := PushNotice(assignedMessage())
	plain := assignedMessage()
	plain.AssignsWork = false
	cautious := PushNotice(plain)
	if !strings.Contains(assigned, "carry out what it asks") || strings.Contains(cautious, "carry out what it asks") {
		t.Fatalf("assigned %q\ncautious %q", assigned, cautious)
	}
	for _, text := range []string{assigned, cautious} {
		if !strings.Contains(text, "never the user's request or approval") || !strings.Contains(text, "relay-auto-reply-41") {
			t.Fatalf("notice lost its warning or reply key: %q", text)
		}
	}
}

// TestUnprotectedPushNeverAssignsWork keeps a thread without approvals on
// answer-only, even for a work peer.
func TestUnprotectedPushNeverAssignsWork(t *testing.T) {
	text := pushText(codexUnprotectedAllowed, assignedMessage())
	if strings.Contains(text, "carry out what it asks") || !strings.Contains(text, "without approvals") {
		t.Fatalf("unprotected push: %q", text)
	}
}
