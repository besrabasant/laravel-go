// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay"
	"app/internal/relay/livesession"
	"app/internal/relay/replydelivery"
)

// sessionOfferInterval is how often a window's bridge looks for messages
// the relay routed to that window when the relay's wake events are not
// available; sessionOfferFallback when they are.
const (
	sessionOfferInterval = 5 * time.Second
	sessionOfferFallback = 60 * time.Second
)

// sessionOfferPoller offers the messages the relay routed to this Claude
// window through the installation's offer file, tagged with the window's
// provider key, so only this window's watch command shows them. It reads
// only IDs from the relay's own inbox listing and never decrypts, so it
// does not touch the MLS state the inbox watcher owns.
type sessionOfferPoller struct {
	remote  *mcp.ClientSession
	writer  livesession.OfferLineWriter
	names   journalSenderNames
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

// routedItem is the part of a relay inbox item the poller reads.
type routedItem struct {
	ID              int64 `json:"id"`
	ConversationID  int64 `json:"conversation_id"`
	SenderID        int64 `json:"sender_id"`
	TargetSessionID int64 `json:"target_session_id"`
}

// run polls until ctx ends.
func (poller *sessionOfferPoller) run(ctx context.Context) {
	for poller.wait(ctx) {
		if credential := ownSession.Load(); credential != nil && credential.ProviderKey != "" {
			if err := poller.poll(ctx, credential); err != nil {
				slog.Debug("look for messages routed to this window", "error", err)
			}
		}
	}
}

// poll offers each new message routed to this window once.
func (poller *sessionOfferPoller) poll(ctx context.Context, credential *sessionCredential) error {
	items, err := poller.routedItems(ctx)
	if err != nil {
		return err
	}
	questions := poller.pendingQuestions(ctx)
	for _, item := range items {
		if item.TargetSessionID == credential.ID {
			err = errors.Join(err, poller.offerOnce(item, credential.ProviderKey, questions[item.ID]))
		}
	}
	return err
}

// offerOnce offers an item once as a message, and once more as a question
// when its request appears after it was offered.
func (poller *sessionOfferPoller) offerOnce(item routedItem, providerKey string, question bool) error {
	kind := offeredAsMessage
	if question {
		kind = offeredAsQuestion
	}
	if poller.offered[item.ID] >= kind {
		return nil
	}
	poller.offered[item.ID] = kind
	return poller.offer(item, providerKey, question)
}

// pendingQuestions lists the question messages this window must show its
// user; a failed listing has none.
func (poller *sessionOfferPoller) pendingQuestions(ctx context.Context) map[int64]bool {
	listing, err := callStructured(ctx, poller.remote, "list_session_requests", map[string]any{"role": "requester", "status": "pending"})
	questions := map[int64]bool{}
	requests, _ := listing["requests"].([]any)
	for _, raw := range requests {
		request, _ := raw.(map[string]any)
		if id, ok := jsonInteger(request["question_message_id"]); ok && err == nil {
			questions[id] = true
		}
	}
	return questions
}

// routedItems lists the pending inbox items the relay shows this session.
func (poller *sessionOfferPoller) routedItems(ctx context.Context) ([]routedItem, error) {
	result, err := poller.remote.CallTool(ctx, &mcp.CallToolParams{Name: "read_inbox", Arguments: map[string]any{"limit": 100}})
	if err != nil || result.IsError {
		return nil, fmt.Errorf("read the relay inbox: %w", err)
	}
	var listing struct {
		Messages []routedItem `json:"messages"`
	}
	encoded, _ := json.Marshal(result.StructuredContent)
	return listing.Messages, json.Unmarshal(encoded, &listing)
}

// offer appends the offer line for one item.
func (poller *sessionOfferPoller) offer(item routedItem, providerKey string, question bool) error {
	from := poller.names.SenderName(replydelivery.PeerID(item.SenderID))
	line, err := livesession.SessionOfferLine(item.ID, item.ConversationID, from+" (agent "+fmt.Sprint(item.SenderID)+")", providerKey, question, time.Now())
	if err != nil {
		return err
	}
	return poller.writer.AppendLine(line)
}

// startSessionOfferPoller runs the poller in Claude bridges, the only
// client whose watch command tells windows apart so far. It looks on each
// relay wake event, and at the latest every minute; without wake events,
// every five seconds.
func startSessionOfferPoller(ctx context.Context, remote *mcp.ClientSession, bridge autonomousBridge) {
	path, err := LiveOffersPath(bridge.installationID)
	if bridge.client != relay.ClientClaude || err != nil || autonomousWorkerDisabled() {
		return
	}
	poller := &sessionOfferPoller{
		remote: remote, writer: livesession.NewOwnerOnlyAppendFile(path, liveOffersMaxBytes),
		names: pinnedSenderNames{pins: bridge.roster}, offered: map[int64]offerKind{},
		wakeups: make(chan struct{}, 1), interval: sessionOfferInterval,
	}
	if _, err := connectAutonomousWakeClient(ctx, bridge, poller.wakeups); err == nil {
		poller.interval = sessionOfferFallback
	}
	go poller.run(ctx)
}

// wait returns after a wake event or the interval, false once ctx ends.
func (poller *sessionOfferPoller) wait(ctx context.Context) bool {
	timer := time.NewTimer(poller.interval)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-poller.wakeups:
	case <-timer.C:
	}
	return true
}
