// SPDX-License-Identifier: MIT
// Version: 1.0.0

package feature_test

import (
	"testing"
	"time"

	"app/internal/relay"
	"app/internal/relay/sqlstore"
	"app/tests"
)

// TestPendingEnrollmentsCountAgentsStillAskingToJoin counts join requests
// until the owner decides them, reports their expiry, and tells the observer
// about each request and decision.
func TestPendingEnrollmentsCountAgentsStillAskingToJoin(t *testing.T) {
	ctx := tests.NewTestClient(t).Context()
	recorder := &activityRecorder{}
	service := relay.NewEnrollmentService(sqlstore.NewSQLStore()).UseActivityObserver(recorder)
	waiting, err := service.Request(ctx, "Kimi Code", relay.ClientClaude)
	must(t, err)
	rejected, err := service.Request(ctx, "Cursor", relay.ClientCodex)
	must(t, err)
	_, err = service.Reject(ctx, rejected.UserCode)
	must(t, err)
	expectChanges(t, recorder, relay.ActivityEnrollmentRequested, relay.ActivityEnrollmentRequested, relay.ActivityEnrollmentDecided)
	counts := pendingCounts(t, ctx)
	expires := waiting.ExpiresAt.Truncate(time.Microsecond) // the database keeps microseconds
	if counts.Enrollments != 1 || counts.NextExpiry == nil || !counts.NextExpiry.Equal(expires) {
		t.Fatalf("counts = %+v, want 1 join request expiring at %v", counts, expires)
	}
}
