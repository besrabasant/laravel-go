// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"strconv"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// answerVerifiedField tells the asking session whether an answer is the one
// the relay bound to its request: "true", "pending" while the answering
// session has not bound it yet, or "false". Only a "true" answer keeps its
// text: until the relay confirms it, any member could have sent it.
const answerVerifiedField = "answer_verified"

// answerBindings (port) returns the answer ID the relay bound to a
// question, 0 while none is bound, or -1 when the request cannot be read.
// Adapter: [mcpAnswerBindings].
type answerBindings interface {
	BoundAnswer(ctx context.Context, questionMessageID int64) int64
}

// verifyAnswers checks every answer among messages against its request.
func verifyAnswers(ctx context.Context, bindings answerBindings, messages []any) {
	for _, raw := range messages {
		if message, ok := raw.(map[string]any); ok && message[answersQuestionField] != nil {
			question, err := strconv.ParseInt(message[answersQuestionField].(string), 10, 64)
			bound := int64(-1)
			if err == nil {
				bound = bindings.BoundAnswer(ctx, question)
			}
			markAnswer(message, bound)
		}
	}
}

// mcpAnswerBindings (adapter) reads the binding with get_session_request.
type mcpAnswerBindings struct {
	remote *mcp.ClientSession
}

// BoundAnswer returns the bound answer, 0 or -1.
func (bindings mcpAnswerBindings) BoundAnswer(ctx context.Context, questionMessageID int64) int64 {
	request, err := callStructured(ctx, bindings.remote, "get_session_request", map[string]any{"question_message_id": questionMessageID})
	if err != nil {
		return -1
	}
	bound, _ := jsonInteger(request["answer_message_id"])
	return bound
}

// markAnswer records the verdict and withholds the text of any answer the
// relay has not bound to this message.
func markAnswer(message map[string]any, bound int64) {
	id, _ := jsonInteger(message["id"])
	switch {
	case bound == id:
		message[answerVerifiedField] = "true"
	case bound == 0:
		withholdAnswer(message, "pending", "answer_not_bound_yet")
	default:
		withholdAnswer(message, "false", "refused_unbound_answer")
	}
}

// withholdAnswer blanks an unconfirmed answer's text and says why.
func withholdAnswer(message map[string]any, verdict, status string) {
	message[answerVerifiedField] = verdict
	message["body"] = ""
	message["history_status"] = status
}
