// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// legacyInboxInput is read_inbox's input before ids_only existed.
type legacyInboxInput struct {
	Limit int `json:"limit,omitempty"`
}

// currentInboxInput is read_inbox's input with ids_only.
type currentInboxInput struct {
	Limit   int  `json:"limit,omitempty"`
	IDsOnly bool `json:"ids_only,omitempty"`
}

// inboxRelay serves read_inbox with input type In and records the calls.
func inboxRelay[In any](calls *[]In) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "test-relay", Version: "test"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "read_inbox"}, func(_ context.Context, _ *mcp.CallToolRequest, input In) (*mcp.CallToolResult, map[string]any, error) {
		*calls = append(*calls, input)
		return nil, map[string]any{"messages": []map[string]any{{"id": 9, "conversation_id": 5, "target_session_id": 3}}}, nil
	})
	return server
}

func TestRoutedItemsAskForIDsOnly(t *testing.T) {
	var calls []currentInboxInput
	inbox := newMCPRoutedInbox(connectInvitationRelay(t, inboxRelay(&calls)))
	items, err := inbox.RoutedItems(context.Background())
	if err != nil || len(items) != 1 || items[0].ID != 9 || len(calls) != 1 || !calls[0].IDsOnly {
		t.Fatalf("items = %+v, err = %v, calls = %+v; want one IDs-only read", items, err, calls)
	}
}

func TestRoutedItemsFallBackOnceForAnOlderRelay(t *testing.T) {
	var calls []legacyInboxInput
	inbox := newMCPRoutedInbox(connectInvitationRelay(t, inboxRelay(&calls)))
	for range 2 {
		items, err := inbox.RoutedItems(context.Background())
		if err != nil || len(items) != 1 || items[0].TargetSessionID != 3 {
			t.Fatalf("items = %+v, err = %v; want the routed item", items, err)
		}
	}
	if !inbox.fullReads.Load() || len(calls) != 2 {
		t.Fatalf("full reads = %v, served calls = %d; want the fallback remembered", inbox.fullReads.Load(), len(calls))
	}
}

// countingRoutedInbox serves fixed items and counts question listings.
type countingRoutedInbox struct {
	items         []routedItem
	questionReads int
}

// RoutedItems returns the fixed items.
func (inbox *countingRoutedInbox) RoutedItems(context.Context) ([]routedItem, error) {
	return inbox.items, nil
}

// PendingQuestions counts the call and lists none.
func (inbox *countingRoutedInbox) PendingQuestions(context.Context) map[int64]bool {
	inbox.questionReads++
	return map[int64]bool{}
}

func TestQuestionsAreListedOnlyForItemsRoutedHere(t *testing.T) {
	inbox := &countingRoutedInbox{items: []routedItem{{ID: 9, TargetSessionID: 4}}}
	poller := &sessionOfferPoller{inbox: inbox, sink: watchFileSink{writer: &recordedLines{}, names: fixedName{}}, offered: map[int64]offerKind{}}
	if err := poller.poll(context.Background(), &sessionCredential{ID: 3, ProviderKey: "claude:a"}); err != nil || inbox.questionReads != 0 {
		t.Fatalf("err = %v, question listings = %d; want none for another window's item", err, inbox.questionReads)
	}
	inbox.items[0].TargetSessionID = 3
	if err := poller.poll(context.Background(), &sessionCredential{ID: 3, ProviderKey: "claude:a"}); err != nil || inbox.questionReads != 1 {
		t.Fatalf("err = %v, question listings = %d; want one", err, inbox.questionReads)
	}
}
