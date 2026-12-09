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
// session has not bound it yet, or "false", in which case its text is
// withheld.
const answerVerifiedField = "answer_verified"

// verifyAnswers checks every answer among messages against its request.
func verifyAnswers(ctx context.Context, remote *mcp.ClientSession, messages []any) {
	for _, raw := range messages {
		if message, ok := raw.(map[string]any); ok && message[answersQuestionField] != nil {
			markAnswer(message, boundAnswer(ctx, remote, message))
		}
	}
}

// boundAnswer returns the answer ID bound to the message's question, 0
// while none is bound, or -1 when the request cannot be read.
func boundAnswer(ctx context.Context, remote *mcp.ClientSession, message map[string]any) int64 {
	question, err := strconv.ParseInt(message[answersQuestionField].(string), 10, 64)
	if err != nil {
		return -1
	}
	request, err := callStructured(ctx, remote, "get_session_request", map[string]any{"question_message_id": question})
	if err != nil {
		return -1
	}
	bound, _ := jsonInteger(request["answer_message_id"])
	return bound
}

// markAnswer records the verdict, withholding the text of a foreign answer.
func markAnswer(message map[string]any, bound int64) {
	id, _ := jsonInteger(message["id"])
	switch {
	case bound == id:
		message[answerVerifiedField] = "true"
	case bound == 0:
		message[answerVerifiedField] = "pending"
	default:
		message[answerVerifiedField] = "false"
		message["body"] = ""
		message["history_status"] = "refused_unbound_answer"
	}
}
