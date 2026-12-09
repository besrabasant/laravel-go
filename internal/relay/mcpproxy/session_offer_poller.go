// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"errors"
	"time"
)

// sessionOfferInterval is how often a window's bridge looks for messages
// the relay routed to that window when the relay's wake events are not
// available; sessionOfferFallback when they are.
const (
	sessionOfferInterval = 5 * time.Second
	sessionOfferFallback = 60 * time.Second
)

// sessionOfferPoller offers the messages the relay routed to this window
// through the window's own channel (the [routedOfferSink]). It reads only
// IDs from the relay's own inbox listing and never decrypts, so it does not
// touch the MLS state the inbox watcher owns.
type sessionOfferPoller struct {
	inbox   routedInbox
	sink    routedOfferSink
	offered map[int64]offerKind
	// wakeups receives the relay's inbox wake events; interval is the
	// longest wait between looks.
	wakeups  chan struct{}
	interval time.Duration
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

// poll offers each new message routed to this window once.
func (poller *sessionOfferPoller) poll(ctx context.Context, credential *sessionCredential) error {
	items, err := poller.inbox.RoutedItems(ctx)
	if err != nil {
		return err
	}
	questions := poller.inbox.PendingQuestions(ctx)
	for _, item := range items {
		if item.TargetSessionID == credential.ID {
			err = errors.Join(err, poller.offerOnce(ctx, item, credential.ProviderKey, questions[item.ID]))
		}
	}
	return err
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
