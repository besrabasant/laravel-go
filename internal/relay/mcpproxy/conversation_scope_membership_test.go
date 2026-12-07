// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"errors"
	"testing"
)

// scopedSend is a send_message call for the scoped conversation.
const scopedSend = `{"conversation_id":9,"idempotency_key":"k","body":"hi"}`

// TestScopedSendIsRefusedWhenConversationIsNotDirect re-checks the local
// roster before each send: a changed group or an unreadable roster refuses
// the send before it reaches the relay.
func TestScopedSendIsRefusedWhenConversationIsNotDirect(t *testing.T) {
	for _, membership := range []scriptedMembership{{direct: false}, {direct: true, err: errors.New("group not found")}} {
		relay := newScopeRelay()
		assertScopedCall(t, connectScopedBridgeWith(t, relay, membership), "send_message", scopedSend, true)
		if calls := relay.callsTo("send_encrypted_message"); len(calls) != 0 {
			t.Fatalf("membership %+v: refused send reached the relay", membership)
		}
	}
}
