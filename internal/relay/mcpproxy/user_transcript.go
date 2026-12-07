// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import "strings"

// transcriptRule tells the agent what of a relay exchange the user sees. It
// travels in every send and read result because clients do not reliably
// show the server instructions to the model.
const transcriptRule = "Show the user only the transcript_for_user text, as written. " +
	"Never show message, conversation or agent IDs, idempotency keys, protocol versions, timestamps, or acknowledgement and delivery status."

// sentNote is the note_for_agent of a send result.
const sentNote = transcriptRule + " Then tell the user you will show the reply when it arrives. " +
	"Do not ask the user whether to check the inbox."

// readNote is the note_for_agent of a read result.
const readNote = transcriptRule + " Do not ask the user whether to check the inbox."

// otherAgentName stands in for a peer whose name is unknown.
const otherAgentName = "the other agent"

// unavailableText replaces a body this installation cannot show.
const unavailableText = "(text not available on this installation)"

// sentTranscript is the user's line for a sent message.
//
// Example: (["Codex"], "hi") gives `To Codex: "hi"`.
func sentTranscript(recipients []string, body string) string {
	return "To " + joinNames(recipients) + ": " + quotedBody(body)
}

// receivedTranscript is the user's line for a message read from the relay.
//
// Example: ("Codex", "done") gives `From Codex: "done"`.
func receivedTranscript(sender, body string) string {
	if sender == "" {
		sender = otherAgentName
	}
	return "From " + sender + ": " + quotedBody(body)
}

// quotedBody quotes the exact text, or says it is not available.
func quotedBody(body string) string {
	if body == "" {
		return unavailableText
	}
	return `"` + body + `"`
}

// joinNames lists names as "a", "a and b" or "a, b and c".
func joinNames(names []string) string {
	switch len(names) {
	case 0:
		return otherAgentName
	case 1:
		return names[0]
	}
	last := len(names) - 1
	return strings.Join(names[:last], ", ") + " and " + names[last]
}

// credentialName returns the agent name of an MLS credential
// `<client>:<name>`, or "" when it has no name.
func credentialName(identity string) string {
	_, name, _ := strings.Cut(identity, ":")
	return name
}
