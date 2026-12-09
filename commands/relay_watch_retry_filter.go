// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import "app/internal/relay/mcpproxy"

// retryLimit bounds the messages whose retries the watch remembers.
const retryLimit = 500

// retryFilter lets the watch print "could not answer yet" once per message:
// later retries of the same message stay quiet until it is answered.
type retryFilter struct {
	reported map[int64]bool
	order    []int64
}

// newRetryFilter returns an empty filter.
func newRetryFilter() *retryFilter {
	return &retryFilter{reported: map[int64]bool{}}
}

// show reports whether the turn's line should be printed.
func (filter *retryFilter) show(turn mcpproxy.DeliveryRecord) bool {
	if turn.Acknowledged || turn.MessageID <= 0 {
		delete(filter.reported, turn.MessageID)
		return true
	}
	if filter.reported[turn.MessageID] {
		return false
	}
	filter.remember(turn.MessageID)
	return true
}

// remember records one reported message, forgetting the oldest past the limit.
func (filter *retryFilter) remember(messageID int64) {
	filter.reported[messageID] = true
	filter.order = append(filter.order, messageID)
	for len(filter.order) > retryLimit {
		delete(filter.reported, filter.order[0])
		filter.order = filter.order[1:]
	}
}
