// SPDX-License-Identifier: MIT
// Version: 1.0.0

package feature_test

import (
	"net/url"
	"testing"

	"app/internal/relay"
	"app/services"
	"app/tests"

	"go.laravel.com/laraveltest"
)

// enrollmentPage is a loopback client with one pending request.
type enrollmentPage struct {
	client    *laraveltest.Client
	challenge relay.EnrollmentChallenge
}

// newEnrollmentPage requests enrollment for "Kimi Code".
func newEnrollmentPage(t *testing.T) enrollmentPage {
	client := tests.NewTestClient(t)
	challenge, err := services.From(client.Context()).Enrollment.Request(client.Context(), "Kimi Code", relay.ClientClaude)
	must(t, err)
	return enrollmentPage{client: client, challenge: challenge}
}

// state is the request's state now.
func (page enrollmentPage) state(t *testing.T) relay.EnrollmentState {
	result, err := services.From(page.client.Context()).Enrollment.Status(page.client.Context(), page.challenge.RequestID, page.challenge.DeviceCode)
	must(t, err)
	return result.State
}

// approve posts an approval with code.
func (page enrollmentPage) approve(code string) {
	page.client.WithIP("127.0.0.1").Post("/relay/enrollments/approve", url.Values{"request_id": {page.challenge.RequestID}, "code": {code}})
}

// TestEnrollmentPageListsRequestsWithoutCodes shows the request, never its code.
func TestEnrollmentPageListsRequestsWithoutCodes(t *testing.T) {
	page := newEnrollmentPage(t)
	page.client.WithIP("127.0.0.1").Get("/relay/enrollments").AssertOK().AssertInertia("Relay/Enrollments").
		AssertSee("Kimi Code").AssertDontSee(page.challenge.UserCode).AssertDontSee(page.challenge.DeviceCode)
}

// TestEnrollmentPageApprovesOnlyWithTheAgentsCode keeps a wrong code pending.
func TestEnrollmentPageApprovesOnlyWithTheAgentsCode(t *testing.T) {
	page := newEnrollmentPage(t)
	page.approve("ZZZZZZZZ")
	if state := page.state(t); state != relay.EnrollmentPending {
		t.Fatalf("after a wrong code: %s", state)
	}
	page.approve(page.challenge.UserCode)
	if state := page.state(t); state != relay.EnrollmentCompleted {
		t.Fatalf("after the right code: %s", state)
	}
}

// TestEnrollmentPageRejects rejects a request.
func TestEnrollmentPageRejects(t *testing.T) {
	page := newEnrollmentPage(t)
	page.client.WithIP("127.0.0.1").Post("/relay/enrollments/reject", url.Values{"request_id": {page.challenge.RequestID}})
	if state := page.state(t); state != relay.EnrollmentRejected {
		t.Fatalf("state = %s", state)
	}
}

// TestEnrollmentPageRefusesCrossSiteAndRemoteRequests keeps the request
// pending for a cross-site form post and a non-loopback client.
func TestEnrollmentPageRefusesCrossSiteAndRemoteRequests(t *testing.T) {
	page := newEnrollmentPage(t)
	form := url.Values{"request_id": {page.challenge.RequestID}, "code": {page.challenge.UserCode}}
	page.client.WithIP("127.0.0.1").WithHeader("Sec-Fetch-Site", "cross-site").Post("/relay/enrollments/approve", form)
	page.client.WithIP("203.0.113.7").WithHeader("Sec-Fetch-Site", "same-origin").Post("/relay/enrollments/approve", form).AssertNotFound()
	if state := page.state(t); state != relay.EnrollmentPending {
		t.Fatalf("state = %s", state)
	}
}
