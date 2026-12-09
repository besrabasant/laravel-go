// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpserver

import (
	"context"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay"
)

// openSessionRequestInput opens a request for a question already sent.
type openSessionRequestInput struct {
	QuestionMessageID int64  `json:"question_message_id" jsonschema:"The encrypted question this session sent to exactly one session of the peer"`
	CorrelationID     string `json:"correlation_id" jsonschema:"The asking task's own ID for this question, unique per agent; repeating it with the same question is safe"`
	ExpiresInMinutes  int    `json:"expires_in_minutes,omitempty" jsonschema:"Optional: minutes the question may wait for its answer (at most 7 days); none waits until answered or cancelled"`
}

// cancelSessionRequestInput names the request to withdraw.
type cancelSessionRequestInput struct {
	RequestID int64 `json:"request_id" jsonschema:"The request this session asked"`
}

// answerSessionRequestInput binds an answer already sent.
type answerSessionRequestInput struct {
	QuestionMessageID int64 `json:"question_message_id" jsonschema:"The question being answered"`
	AnswerMessageID   int64 `json:"answer_message_id" jsonschema:"The encrypted answer this session sent to the asking session"`
}

// getSessionRequestInput names one request.
type getSessionRequestInput struct {
	RequestID         int64 `json:"request_id,omitempty" jsonschema:"The request ID"`
	QuestionMessageID int64 `json:"question_message_id,omitempty" jsonschema:"Or the question message that opened it"`
}

// listSessionRequestsInput selects a session's requests.
type listSessionRequestsInput struct {
	Role   string `json:"role" jsonschema:"requester: questions this session must show its user; executor: questions this session asked"`
	Status string `json:"status,omitempty" jsonschema:"pending, answered, cancelled or expired; empty for all"`
}

// listSessionRequestsOutput lists requests.
type listSessionRequestsOutput struct {
	Requests []relay.SessionRequest `json:"requests"`
}

// registerSessionRequestTools adds the session request tools. Every one
// needs the caller's proven session (the X-Relay-Session header).
func registerSessionRequestTools(server *mcp.Server, handlers toolHandlers) {
	mcp.AddTool[openSessionRequestInput, relay.SessionRequest](server, &mcp.Tool{Name: "open_session_request", Description: "Record that a question this session sent to one session of a peer asks that session's user, so the answer can be bound to it"}, handlers.openSessionRequest)
	mcp.AddTool[answerSessionRequestInput, relay.SessionRequest](server, &mcp.Tool{Name: "answer_session_request", Description: "Bind the answer this session sent to the asking session; only the session the question went to may answer, and only once"}, handlers.answerSessionRequest)
	mcp.AddTool[cancelSessionRequestInput, relay.SessionRequest](server, &mcp.Tool{Name: "cancel_session_request", Description: "Withdraw a question this session asked that is still waiting; the asked session can no longer answer it"}, handlers.cancelSessionRequest)
	mcp.AddTool[getSessionRequestInput, relay.SessionRequest](server, &mcp.Tool{Name: "get_session_request", Description: "Show one request's status, its bound answer and whether both sessions are online, to its two sessions only", Annotations: readOnlyAnnotations}, handlers.getSessionRequest)
	mcp.AddTool[listSessionRequestsInput, listSessionRequestsOutput](server, &mcp.Tool{Name: "list_session_requests", Description: "List this session's requests as requester or executor", Annotations: readOnlyAnnotations}, handlers.listSessionRequests)
}

// openSessionRequest opens a request for the caller's session.
func (h toolHandlers) openSessionRequest(ctx context.Context, _ *mcp.CallToolRequest, input openSessionRequestInput) (*mcp.CallToolResult, relay.SessionRequest, error) {
	id, err := agentID(ctx)
	if err != nil {
		return nil, relay.SessionRequest{}, err
	}
	lifetime := time.Duration(input.ExpiresInMinutes) * time.Minute
	request, err := h.relay.OpenSessionRequest(ctx, id, sessionID(ctx), input.QuestionMessageID, input.CorrelationID, lifetime)
	return nil, request, toolError(err)
}

// answerSessionRequest binds the caller session's answer.
func (h toolHandlers) answerSessionRequest(ctx context.Context, _ *mcp.CallToolRequest, input answerSessionRequestInput) (*mcp.CallToolResult, relay.SessionRequest, error) {
	id, err := agentID(ctx)
	if err != nil {
		return nil, relay.SessionRequest{}, err
	}
	request, err := h.relay.AnswerSessionRequest(ctx, id, sessionID(ctx), input.QuestionMessageID, input.AnswerMessageID)
	return nil, request, toolError(err)
}

// getSessionRequest shows one request to one of its sessions.
func (h toolHandlers) getSessionRequest(ctx context.Context, _ *mcp.CallToolRequest, input getSessionRequestInput) (*mcp.CallToolResult, relay.SessionRequest, error) {
	id, err := agentID(ctx)
	if err != nil {
		return nil, relay.SessionRequest{}, err
	}
	request, err := h.relay.SessionRequestFor(ctx, id, sessionID(ctx), input.RequestID, input.QuestionMessageID)
	return nil, request, toolError(err)
}

// listSessionRequests lists the caller session's requests.
func (h toolHandlers) listSessionRequests(ctx context.Context, _ *mcp.CallToolRequest, input listSessionRequestsInput) (*mcp.CallToolResult, listSessionRequestsOutput, error) {
	if _, err := agentID(ctx); err != nil {
		return nil, listSessionRequestsOutput{}, err
	}
	requests, err := h.relay.SessionRequestsFor(ctx, sessionID(ctx), relay.RequestRole(input.Role), relay.RequestStatus(input.Status))
	return nil, listSessionRequestsOutput{Requests: requests}, toolError(err)
}

// cancelSessionRequest withdraws a request the caller's session asked.
func (h toolHandlers) cancelSessionRequest(ctx context.Context, _ *mcp.CallToolRequest, input cancelSessionRequestInput) (*mcp.CallToolResult, relay.SessionRequest, error) {
	id, err := agentID(ctx)
	if err != nil {
		return nil, relay.SessionRequest{}, err
	}
	request, err := h.relay.CancelSessionRequest(ctx, id, sessionID(ctx), input.RequestID)
	return nil, request, toolError(err)
}
