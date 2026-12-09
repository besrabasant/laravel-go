// SPDX-License-Identifier: MIT
// Version: 1.0.0

package feature_test

import (
	"errors"
	"net/url"
	"testing"

	"app/internal/relay"
	"app/services"
)

// joinGroup asks to enroll "Codex" in the page's group.
func (page enrollmentPage) joinGroup(t *testing.T) relay.EnrollmentChallenge {
	member, err := services.From(page.client.Context()).Enrollment.RequestInGroup(page.client.Context(), "Codex", relay.ClientCodex, page.challenge.RequestID, page.challenge.DeviceCode)
	must(t, err)
	return member
}

// stateOf is a challenge's state now.
func (page enrollmentPage) stateOf(t *testing.T, challenge relay.EnrollmentChallenge) relay.EnrollmentState {
	result, err := services.From(page.client.Context()).Enrollment.Status(page.client.Context(), challenge.RequestID, challenge.DeviceCode)
	must(t, err)
	return result.State
}

// TestOneCodeApprovesTheWholeGroup shows the group as one card and lets its
// leader's code approve both agents, each of which collects its own token.
func TestOneCodeApprovesTheWholeGroup(t *testing.T) {
	page := newEnrollmentPage(t)
	member := page.joinGroup(t)
	page.client.WithIP("127.0.0.1").Get("/relay/enrollments").AssertSee("Kimi Code").AssertSee("Codex").AssertDontSee(member.RequestID)
	page.approve(page.challenge.UserCode)
	if page.state(t) != relay.EnrollmentCompleted || page.stateOf(t, member) != relay.EnrollmentCompleted {
		t.Fatal("the group was not approved as one")
	}
}

// TestRejectingTheLeaderRejectsTheGroup rejects every agent of the group.
func TestRejectingTheLeaderRejectsTheGroup(t *testing.T) {
	page := newEnrollmentPage(t)
	member := page.joinGroup(t)
	page.client.WithIP("127.0.0.1").Post("/relay/enrollments/reject", url.Values{"request_id": {page.challenge.RequestID}})
	if page.stateOf(t, member) != relay.EnrollmentRejected {
		t.Fatal("the member was not rejected")
	}
}

// TestJoiningAGroupNeedsTheLeadersDeviceCode refuses a request that cannot
// prove it started the group's first request.
func TestJoiningAGroupNeedsTheLeadersDeviceCode(t *testing.T) {
	page := newEnrollmentPage(t)
	_, err := services.From(page.client.Context()).Enrollment.RequestInGroup(page.client.Context(), "Codex", relay.ClientCodex, page.challenge.RequestID, "not-the-device-code")
	if !errors.Is(err, relay.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
}
