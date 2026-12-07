// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// TestLongBodyIsCutOnARuneBoundaryWithANote checks the cap with multi-byte
// runes straddling the limit, and that a short body passes unchanged.
func TestLongBodyIsCutOnARuneBoundaryWithANote(t *testing.T) {
	message := sampleLiveMessage
	message.Body = "a" + strings.Repeat("é", maxPushedBodyBytes)
	text := pushedPeerText(message)
	kept, note, found := strings.Cut(text, "\n[truncated; read the full text with read_inbox message 41]")
	if !found || note != "" || len(kept) > maxPushedBodyBytes || len(kept) < maxPushedBodyBytes-1 || !utf8.ValidString(kept) {
		t.Fatalf("kept %d bytes, valid %v, note found %v", len(kept), utf8.ValidString(kept), found)
	}
	message.Body = "short"
	if text := pushedPeerText(message); text != "short" {
		t.Fatalf("short body changed: %q", text)
	}
}

// TestNoticeRechecksAndUsesTheSharedReplyKey checks that the session is told
// to re-read the inbox first and to reply under the background turn's key,
// which the agent line carries.
func TestNoticeRechecksAndUsesTheSharedReplyKey(t *testing.T) {
	notice := HandlingNotice(sampleLiveMessage)
	read, reply := strings.Index(notice, "read_inbox"), strings.Index(notice, "send_message")
	if read < 0 || reply < read || !strings.Contains(AgentReferenceLine(sampleLiveMessage), "reply key relay-auto-reply-41") {
		t.Fatalf("notice %q", notice)
	}
}
