// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"strconv"
	"unicode/utf8"

	"app/internal/relay/replydelivery"
)

// maxPushedBodyBytes caps the peer text a push carries into a session, so one
// large message cannot flood the session's context. The full text stays in
// the inbox.
const maxPushedBodyBytes = 32 * 1024

// pushedPeerText is the sanitized message body a push carries, cut to
// [maxPushedBodyBytes] on a rune boundary with a note naming the message to
// read in full. Callers escape it for their own framing afterwards.
//
// Example: a 40 KiB body becomes its first 32 KiB, then
// "\n[truncated; read the full text with read_inbox message 41]".
func pushedPeerText(message replydelivery.LiveMessage) string {
	text := sanitizePeerText(message.Body)
	if len(text) <= maxPushedBodyBytes {
		return text
	}
	return text[:runeBoundary(text, maxPushedBodyBytes)] + truncationNote(message.Message.ID)
}

// runeBoundary returns the largest index at most limit that starts a rune.
func runeBoundary(text string, limit int) int {
	for limit > 0 && !utf8.RuneStart(text[limit]) {
		limit--
	}
	return limit
}

// truncationNote tells the session where the rest of the text is.
func truncationNote(messageID replydelivery.MessageID) string {
	return "\n[truncated; read the full text with read_inbox message " + strconv.FormatInt(int64(messageID), 10) + "]"
}
