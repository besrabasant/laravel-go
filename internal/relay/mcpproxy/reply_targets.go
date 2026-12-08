// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"strconv"
	"strings"
	"sync"
)

// replyTargetLimit bounds the remembered senders.
const replyTargetLimit = 500

// replyTargetCache remembers which session sent each message this bridge
// decrypted, so a reply goes back to that session.
type replyTargetCache struct {
	mu        sync.Mutex
	byMessage map[int64]int64
	order     []int64
}

// replyTargets is this process's cache; reply turns read their inbox
// before answering, so it holds the message they answer.
var replyTargets = &replyTargetCache{byMessage: map[int64]int64{}}

// Remember records the session that sent a message, keeping the newest.
func (cache *replyTargetCache) Remember(messageID, session int64) {
	if messageID <= 0 || session <= 0 {
		return
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if _, known := cache.byMessage[messageID]; !known {
		cache.order = append(cache.order, messageID)
	}
	cache.byMessage[messageID] = session
	for len(cache.order) > replyTargetLimit {
		delete(cache.byMessage, cache.order[0])
		cache.order = cache.order[1:]
	}
}

// Lookup returns the session that sent messageID, or 0.
func (cache *replyTargetCache) Lookup(messageID int64) int64 {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	return cache.byMessage[messageID]
}

// targetFor picks the send's target session: the explicit one, else the
// session that sent the message being answered (named directly or by the
// standard reply key), else none.
func targetFor(input encryptedSendInput) int64 {
	if input.TargetSessionID > 0 {
		return input.TargetSessionID
	}
	replyTo := input.ReplyToMessageID
	if replyTo <= 0 {
		replyTo = repliedMessage(input.IdempotencyKey)
	}
	return replyTargets.Lookup(replyTo)
}

// repliedMessage reads the message ID from a "relay-auto-reply-<id>" key.
func repliedMessage(key string) int64 {
	raw, found := strings.CutPrefix(key, "relay-auto-reply-")
	if !found {
		return 0
	}
	id, _ := strconv.ParseInt(raw, 10, 64)
	return id
}
