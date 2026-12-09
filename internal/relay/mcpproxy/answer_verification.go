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
// text: until the relay confirms it, any member could have sent it. Every
// other message is marked "not_an_answer", so a message that only claims
// to answer a question, without the header, is never taken for one.
const answerVerifiedField = "answer_verified"

// answerBindings (port) returns the answer ID the relay bound to a
// question, 0 while none is bound, or -1 when the request cannot be read.
// Adapter: [mcpAnswerBindings].
type answerBindings interface {
	BoundAnswer(ctx context.Context, questionMessageID int64) int64
}

// notAnAnswer marks a message that answers no question of this session.
const notAnAnswer = "not_an_answer"

// verifyAnswers checks every answer among messages against its request and
// marks every other message as not an answer.
func verifyAnswers(ctx context.Context, bindings answerBindings, messages []any) {
	for _, raw := range messages {
		message, ok := raw.(map[string]any)
		switch {
		case !ok:
		case message[answersQuestionField] != nil:
			markAnswer(message, boundAnswerOf(ctx, bindings, message))
		default:
			message[answerVerifiedField] = notAnAnswer
		}
	}
}

// boundAnswerOf returns the answer bound to the question message answers,
// or -1 when its question ID does not parse.
func boundAnswerOf(ctx context.Context, bindings answerBindings, message map[string]any) int64 {
	question, err := strconv.ParseInt(message[answersQuestionField].(string), 10, 64)
	if err != nil {
		return -1
	}
	return bindings.BoundAnswer(ctx, question)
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
