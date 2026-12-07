// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import "strconv"

// ReplyIdempotencyKey is the one idempotency key every reply to a message
// uses, whether a live session or a background turn sends it. The relay keeps
// one message per sender and key, and the local outbox refuses a second body
// under the same key, so at most one reply per message is ever stored.
//
// Example: ReplyIdempotencyKey(41) is "relay-auto-reply-41".
func ReplyIdempotencyKey(messageID MessageID) string {
	return "relay-auto-reply-" + strconv.FormatInt(int64(messageID), 10)
}
