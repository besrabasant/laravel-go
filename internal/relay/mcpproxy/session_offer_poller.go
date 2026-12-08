// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay"
	"app/internal/relay/livesession"
	"app/internal/relay/replydelivery"
)

// sessionOfferInterval is how often a window's bridge looks for messages
// the relay routed to that window.
const sessionOfferInterval = 5 * time.Second

// sessionOfferPoller offers the messages the relay routed to this Claude
// window through the installation's offer file, tagged with the window's
// provider key, so only this window's watch command shows them. It reads
// only IDs from the relay's own inbox listing and never decrypts, so it
// does not touch the MLS state the inbox watcher owns.
type sessionOfferPoller struct {
	remote  *mcp.ClientSession
	writer  livesession.OfferLineWriter
	names   journalSenderNames
	offered map[int64]bool
}

// routedItem is the part of a relay inbox item the poller reads.
type routedItem struct {
	ID              int64 `json:"id"`
	ConversationID  int64 `json:"conversation_id"`
	SenderID        int64 `json:"sender_id"`
	TargetSessionID int64 `json:"target_session_id"`
}

// run polls until ctx ends.
func (poller *sessionOfferPoller) run(ctx context.Context) {
	for waitFor(ctx, sessionOfferInterval) {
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
	for _, item := range items {
		if item.TargetSessionID == credential.ID && !poller.offered[item.ID] {
			if err := poller.offer(item, credential.ProviderKey); err != nil {
				return err
			}
			poller.offered[item.ID] = true
		}
	}
	return nil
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
func (poller *sessionOfferPoller) offer(item routedItem, providerKey string) error {
	from := poller.names.SenderName(replydelivery.PeerID(item.SenderID))
	line, err := livesession.SessionOfferLine(item.ID, item.ConversationID, from+" (agent "+fmt.Sprint(item.SenderID)+")", providerKey, time.Now())
	if err != nil {
		return err
	}
	return poller.writer.AppendLine(line)
}

// startSessionOfferPoller runs the poller in Claude bridges, the only
// client whose watch command tells windows apart so far.
func startSessionOfferPoller(ctx context.Context, remote *mcp.ClientSession, client relay.AgentClient, installationID string, pins groupRoster) {
	path, err := LiveOffersPath(installationID)
	if client != relay.ClientClaude || err != nil || autonomousWorkerDisabled() {
		return
	}
	poller := &sessionOfferPoller{
		remote: remote, writer: livesession.NewOwnerOnlyAppendFile(path, liveOffersMaxBytes),
		names: pinnedSenderNames{pins: pins}, offered: map[int64]bool{},
	}
	go poller.run(ctx)
}
