// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"errors"
)

// sessionOfferPoller offers the messages the relay routed to this window
// through the window's own channel (the [routedOfferSink]). It reads only
// IDs from the relay's own inbox listing and never decrypts, so it does not
// touch the MLS state the inbox watcher owns.
type sessionOfferPoller struct {
	inbox   routedInbox
	sink    routedOfferSink
	offered map[int64]offerKind
	// wake is the bridge's shared wake source and wakeups its
	// subscription; intervals are the longest waits between looks.
	wake      *relayWake
	wakeups   <-chan struct{}
	intervals pollIntervals
}

// offerKind is how a message was last offered to the window.
type offerKind int

const (
	notOffered offerKind = iota
	offeredAsMessage
	offeredAsQuestion
)

// routedInbox (port) lists what the relay routed to this window: the
// pending inbox items and the questions it must show its user. Adapter:
// [mcpRoutedInbox].
type routedInbox interface {
	RoutedItems(ctx context.Context) ([]routedItem, error)
	PendingQuestions(ctx context.Context) map[int64]bool
}

// routedItem is the part of a relay inbox item the poller reads.
type routedItem struct {
	ID              int64 `json:"id"`
	ConversationID  int64 `json:"conversation_id"`
	SenderID        int64 `json:"sender_id"`
	TargetSessionID int64 `json:"target_session_id"`
}

// poll offers each new message routed to this window once. Pending
// questions are listed only when something is routed to this window.
func (poller *sessionOfferPoller) poll(ctx context.Context, credential *sessionCredential) error {
	items, err := poller.inbox.RoutedItems(ctx)
	if err != nil {
		return err
	}
	mine := itemsFor(items, credential.ID)
	if len(mine) == 0 {
		return nil
	}
	questions := poller.inbox.PendingQuestions(ctx)
	for _, item := range mine {
		err = errors.Join(err, poller.offerOnce(ctx, item, credential.ProviderKey, questions[item.ID]))
	}
	return err
}

// itemsFor keeps the items targeted to sessionID.
func itemsFor(items []routedItem, sessionID int64) []routedItem {
	var mine []routedItem
	for _, item := range items {
		if item.TargetSessionID == sessionID {
			mine = append(mine, item)
		}
	}
	return mine
}

// offerOnce offers an item once as a message, and once more as a question
// when its request appears after it was offered. A failed offer is tried
// again on the next look.
func (poller *sessionOfferPoller) offerOnce(ctx context.Context, item routedItem, providerKey string, question bool) error {
	kind := offeredAsMessage
	if question {
		kind = offeredAsQuestion
	}
	if poller.offered[item.ID] >= kind {
		return nil
	}
	if err := poller.sink.OfferRouted(ctx, item, providerKey, question); err != nil {
		return err
	}
	poller.offered[item.ID] = kind
	return nil
}
