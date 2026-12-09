// SPDX-License-Identifier: MIT
// Version: 1.0.0

package feature_test

import (
	"encoding/base64"
	"errors"
	"fmt"
	"testing"

	"app/internal/relay"
)

// TestASessionMaySendSixtyMessagesAnHour refuses the next new message but
// still accepts a repeat of a stored one, and leaves other sessions free.
func TestASessionMaySendSixtyMessagesAnHour(t *testing.T) {
	f := newRequestFixture(t)
	route := relay.Route{SenderSession: f.executor.ID}
	for i := range relay.SendsPerHour {
		f.send(t, fmt.Sprintf("m-%d", i), route)
	}
	body := base64.StdEncoding.EncodeToString([]byte("envelope extra"))
	if _, err := f.service.SendRoutedMessage(f.ctx, f.sender.ID, f.conversation.ID, "extra", body, route); !errors.Is(err, relay.ErrRateLimited) {
		t.Fatalf("message over the budget: %v", err)
	}
	f.send(t, "m-0", route)
	f.send(t, "other-session", relay.Route{})
}
