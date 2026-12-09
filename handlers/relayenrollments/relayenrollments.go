// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Package relayenrollments is the local dashboard's page for approving or
// rejecting agent enrollment requests. It is an adapter over the
// enrollment use cases: it shows each request without its code, and
// approves one only when the approver types the code the agent shows.
package relayenrollments

import (
	"cmp"
	"context"
	"errors"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/relay"
	"app/services"
)

// decisions (port) is what the page needs from the enrollment core.
type decisions interface {
	Pending(ctx context.Context) ([]relay.EnrollmentRequest, error)
	ApproveRequest(ctx context.Context, requestID, code string) (relay.EnrollmentRequest, error)
	RejectRequest(ctx context.Context, requestID string) (relay.EnrollmentRequest, error)
}

// pendingRow is one request, or one group set up together, as the page
// shows it: never its code.
type pendingRow struct {
	ID        string         `json:"id"`
	Agents    []pendingAgent `json:"agents"`
	CreatedAt time.Time      `json:"created_at"`
	ExpiresAt time.Time      `json:"expires_at"`
}

// pendingAgent is one agent asking to join.
type pendingAgent struct {
	Name   string `json:"name"`
	Client string `json:"client"`
}

// decisionsOf is the request's enrollment service.
func decisionsOf(r *web.Request) decisions { return services.From(r.Context()).Enrollment }

// Show lists the pending requests.
func Show(r *web.Request) *web.Response {
	pending, err := decisionsOf(r).Pending(r.Context())
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Relay/Enrollments", inertia.Props{"requests": groupedRows(pending)})
}

// groupedRows lists each group's leader with every agent of its group.
func groupedRows(pending []relay.EnrollmentRequest) []pendingRow {
	rows := make([]pendingRow, 0, len(pending))
	index := map[string]int{}
	for _, request := range pending {
		if request.GroupID == "" {
			index[request.ID] = len(rows)
			rows = append(rows, pendingRow{ID: request.ID, CreatedAt: request.CreatedAt, ExpiresAt: request.ExpiresAt})
		}
	}
	for _, request := range pending {
		if at, ok := index[cmp.Or(request.GroupID, request.ID)]; ok {
			rows[at].Agents = append(rows[at].Agents, pendingAgent{Name: request.Name, Client: string(request.Client)})
		}
	}
	return rows
}

// ApproveForm is an approval: the request and the code the agent shows.
type ApproveForm struct {
	RequestID string `json:"request_id"`
	Code      string `json:"code"`
}

// Rules requires both fields.
func (form *ApproveForm) Rules() validation.Rules {
	return validation.For(form,
		rule.Field(&form.RequestID, rule.Required, rule.Max(128)),
		rule.Field(&form.Code, rule.Required, rule.Max(32)),
	)
}

// Approve approves the request when the code matches.
func Approve(r *web.Request) *web.Response {
	form, err := r.Validate[ApproveForm]()
	if err != nil {
		return web.Fail(err)
	}
	request, err := decisionsOf(r).ApproveRequest(r.Context(), form.RequestID, form.Code)
	return decided(r, err, "Approved "+request.Name+" and any agents set up with it. They finish setting up on their own.",
		"code", "This code does not match the request. Check the code shown by the agent.")
}

// RejectForm is a rejection of one request.
type RejectForm struct {
	RequestID string `json:"request_id"`
}

// Rules requires the request.
func (form *RejectForm) Rules() validation.Rules {
	return validation.For(form, rule.Field(&form.RequestID, rule.Required, rule.Max(128)))
}

// Reject rejects the request.
func Reject(r *web.Request) *web.Response {
	form, err := r.Validate[RejectForm]()
	if err != nil {
		return web.Fail(err)
	}
	request, err := decisionsOf(r).RejectRequest(r.Context(), form.RequestID)
	return decided(r, err, "Rejected "+request.Name+".", "request_id", "")
}

// decided returns to the list with done as its status line, or to the form
// with a plain message for a wrong code or a request no longer pending.
func decided(r *web.Request, err error, done, field, invalidMessage string) *web.Response {
	switch {
	case err == nil:
		r.Session().Flash("status", done)
		return web.Redirect("/relay/enrollments")
	case errors.Is(err, relay.ErrInvalid) && invalidMessage != "":
		return inputError(field, invalidMessage)
	case errors.Is(err, relay.ErrNotFound):
		return inputError("request_id", "This request is no longer pending. It may have expired or been decided already.")
	}
	return web.Fail(err)
}

// inputError fails the form with one message on field.
func inputError(field, message string) *web.Response {
	return web.Fail(&web.InputError{Fields: validation.Errors{{Field: field, Messages: []string{message}}}})
}
