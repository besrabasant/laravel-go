// SPDX-License-Identifier: MIT
// Version: 1.0.0

package feature_test

import (
	"testing"

	"app/internal/relay"
)

func TestInboxIDsListRoutingWithoutCiphertext(t *testing.T) {
	f := newSessionFixture(t)
	targeted := f.send(t, "for-a", relay.Route{TargetSession: f.windowA.ID})
	shared := f.send(t, "for-all", relay.Route{})
	items, err := f.service.InboxIDs(f.ctx, f.receiver.ID, f.windowA.ID, 0)
	must(t, err)
	if len(items) != 2 || items[0].ID != targeted.ID || items[1].ID != shared.ID {
		t.Fatalf("window A IDs = %+v, want [%d %d]", items, targeted.ID, shared.ID)
	}
	for _, item := range items {
		if item.Ciphertext != "" || item.Body != "" || item.IdempotencyKey != "" {
			t.Fatalf("item %d carried content: %+v", item.ID, item)
		}
	}
	assertTargetedTo(t, items[0], f.windowA.ID)
}

// assertTargetedTo checks the item kept its target session.
func assertTargetedTo(t *testing.T, item relay.Message, session int64) {
	t.Helper()
	if item.TargetSessionID == nil || *item.TargetSessionID != session {
		t.Fatalf("targeted item lost its target: %+v", item)
	}
}

func TestAgentLevelInboxIDsSkipTargetedItems(t *testing.T) {
	f := newSessionFixture(t)
	f.send(t, "for-a", relay.Route{TargetSession: f.windowA.ID})
	shared := f.send(t, "for-all", relay.Route{})
	items, err := f.service.InboxIDs(f.ctx, f.receiver.ID, 0, 0)
	must(t, err)
	if len(items) != 1 || items[0].ID != shared.ID {
		t.Fatalf("agent-level IDs = %+v, want only %d", items, shared.ID)
	}
}
