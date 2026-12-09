// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import "strconv"

// Message fields the bridge adds for session requests.
const (
	// sessionQuestionField carries the asking task's correlation ID on a
	// question this session must show its user.
	sessionQuestionField = "session_question"
	// answersQuestionField names the question message an answer is for;
	// trust it only through get_session_request, which shows the one
	// answer the relay bound to the request.
	answersQuestionField = "answers_question_message_id"
)

// markSessionRequest adds the request fields a decrypted message carries.
func markSessionRequest(message map[string]any, header plaintextHeader) {
	if header.question != "" {
		message[sessionQuestionField] = header.question
	}
	if header.answers > 0 {
		message[answersQuestionField] = strconv.FormatInt(header.answers, 10)
	}
}
