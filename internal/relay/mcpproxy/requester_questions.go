// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

// askUserViaField names, on each peer message, the tool that carries a
// question for the user who sent it: ask_session_user when the sending
// session is registered, otherwise send_message in the same conversation.
const askUserViaField = "ask_user_via"

// Question routes a session can be told to use.
const (
	askViaSessionRequest = "ask_session_user"
	askViaMessage        = "send_message"
)

// requesterQuestionGuidance tells a session working on a peer's request
// where its questions for a user belong: with the user who sent the
// request, who is waiting in that session, not in this window.
const requesterQuestionGuidance = "When work on a peer's request needs a user to decide, confirm or supply something, ask the user of the session that sent it, " +
	"as the message's ask_user_via says: ask_session_user with its conversation_id and sender_session_id, or, when it has none, a send_message reply in the same conversation. " +
	"Do not ask only in your own window; the requester's user is waiting there, not here."

// markAskUserVia records how a question reaches the sender of message.
// Strategy: a registered sending session gets a bound session request; any
// other sender gets an ordinary reply.
func markAskUserVia(message map[string]any) {
	if session, ok := jsonInteger(message["sender_session_id"]); ok && session > 0 {
		message[askUserViaField] = askViaSessionRequest
		return
	}
	message[askUserViaField] = askViaMessage
}
