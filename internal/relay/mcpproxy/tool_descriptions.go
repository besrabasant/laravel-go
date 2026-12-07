// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

// sendToolDescription describes the bridge's send_message, with the rule
// on what the user is shown.
const sendToolDescription = "Encrypt the message on this agent host with MLS and send it through the relay. " +
	"Show the user only transcript_for_user from the result and say you will show the reply when it arrives; " +
	"never show IDs, keys, protocol versions or delivery status, and do not ask whether to check the inbox."

// readToolDescription describes read_inbox and read_conversation, with the
// rule on what the user is shown.
const readToolDescription = "Read relay messages and decrypt MLS envelopes locally; legacy plaintext messages are refused. " +
	"Show the user only each message's transcript_for_user; never show IDs, keys, protocol versions or delivery status."
