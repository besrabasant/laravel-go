// SPDX-License-Identifier: MIT
// Version: 1.0.0

package feature_test

import (
	"errors"
	"fmt"
	"testing"

	"app/internal/relay"
)

// TestASessionMayOpenTenRequestsAnHour refuses the eleventh new request but
// still accepts a repeat of an earlier one.
func TestASessionMayOpenTenRequestsAnHour(t *testing.T) {
	f := newRequestFixture(t)
	first, _ := f.ask(t, "task-0")
	for i := 1; i < relay.SessionAsksPerHour; i++ {
		f.ask(t, fmt.Sprintf("task-%d", i))
	}
	extra := f.send(t, "question-extra", relay.Route{SenderSession: f.executor.ID, TargetSession: f.windowA.ID})
	_, err := f.service.OpenSessionRequest(f.ctx, f.sender.ID, f.executor.ID, extra.ID, "task-extra", 0)
	if !errors.Is(err, relay.ErrRateLimited) {
		t.Fatalf("eleventh request: %v", err)
	}
	if _, err := f.service.OpenSessionRequest(f.ctx, f.sender.ID, f.executor.ID, first.ID, "task-0", 0); err != nil {
		t.Fatalf("repeat of the first request: %v", err)
	}
}
