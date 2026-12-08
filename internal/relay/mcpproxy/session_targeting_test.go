// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import "testing"

// TestPlaintextHeaderCarriesTheTargetSession reads back the session label
// and target a sender wrote before the body.
func TestPlaintextHeaderCarriesTheTargetSession(t *testing.T) {
	wrapped := plaintextHeader{session: "orchestrator", target: 7}.wrap("hello")
	header, body := readPlaintextHeader(string(wrapped))
	if header.session != "orchestrator" || header.target != 7 || body != "hello" {
		t.Fatalf("header = %+v, body = %q", header, body)
	}
}

// TestReplyGoesBackToTheSendingSession targets a reply by its reply key.
func TestReplyGoesBackToTheSendingSession(t *testing.T) {
	replyTargets.Remember(501, 9)
	if got := targetFor(encryptedSendInput{IdempotencyKey: "relay-auto-reply-501"}); got != 9 {
		t.Fatalf("target = %d, want 9", got)
	}
	if got := targetFor(encryptedSendInput{IdempotencyKey: "note-1", TargetSessionID: 3}); got != 3 {
		t.Fatalf("explicit target = %d, want 3", got)
	}
}

// TestRelayRoutingMustMatchTheEncryptedTarget refuses a message the relay
// routed to another session than the sender encrypted it for.
func TestRelayRoutingMustMatchTheEncryptedTarget(t *testing.T) {
	if !routedAsEncrypted(map[string]any{"target_session_id": float64(7)}, 7) {
		t.Fatal("matching routing was refused")
	}
	if routedAsEncrypted(map[string]any{}, 7) || routedAsEncrypted(map[string]any{"target_session_id": float64(8)}, 7) {
		t.Fatal("changed routing was accepted")
	}
}
