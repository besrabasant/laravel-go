// SPDX-License-Identifier: MIT
// Version: 1.0.0

package feature_test

import (
	"testing"

	"go.laravel.com/schema"

	"app/tests"
)

func TestSessionRequestListingsHaveIndexes(t *testing.T) {
	ctx := tests.NewTestClient(t).Context()
	for _, columns := range [][]string{
		{"requester_session_id", "status", "id"},
		{"executor_session_id", "status", "id"},
		{"executor_agent_id", "created_at"},
	} {
		found, err := schema.HasIndex(ctx, "relay_session_requests", columns...)
		if err != nil || !found {
			t.Fatalf("index on %v: found = %v, err = %v", columns, found, err)
		}
	}
}
