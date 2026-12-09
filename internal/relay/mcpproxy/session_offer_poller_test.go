// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"app/internal/relay/replydelivery"
)

// recordedLines is an offer writer that keeps the lines.
type recordedLines struct{ lines [][]byte }

// AppendLine keeps one line.
func (writer *recordedLines) AppendLine(line []byte) error {
	writer.lines = append(writer.lines, line)
	return nil
}

// fixedName names every sender "Codex".
type fixedName struct{}

// SenderName returns "Codex".
func (fixedName) SenderName(replydelivery.PeerID) string { return "Codex" }

// TestMessagesAreOfferedOnceAndQuestionsOnceMore offers a message once,
// then once more as a question when its request appears.
func TestMessagesAreOfferedOnceAndQuestionsOnceMore(t *testing.T) {
	writer := &recordedLines{}
	poller := &sessionOfferPoller{sink: watchFileSink{writer: writer, names: fixedName{}}, offered: map[int64]offerKind{}}
	item := routedItem{ID: 9, ConversationID: 5, SenderID: 1, TargetSessionID: 3}
	for _, question := range []bool{false, false, true, true} {
		if err := poller.offerOnce(context.Background(), item, "claude:a", question); err != nil {
			t.Fatal(err)
		}
	}
	if len(writer.lines) != 2 {
		t.Fatalf("lines = %d, want 2", len(writer.lines))
	}
	assertQuestionLine(t, writer.lines[1], "claude:a")
}

// assertQuestionLine checks a line is a question for the window key.
func assertQuestionLine(t *testing.T, line []byte, key string) {
	var offer struct {
		Question bool   `json:"question"`
		For      string `json:"for"`
	}
	if err := json.Unmarshal(line, &offer); err != nil || !offer.Question || offer.For != key {
		t.Fatalf("question line = %+v, %v", offer, err)
	}
}

// TestCodexNoticeCarriesNoPeerText pushes only fixed text, and refuses
// while the bridge's own thread is unknown.
func TestCodexNoticeCarriesNoPeerText(t *testing.T) {
	notice := routedNotice(routedItem{ID: 9, ConversationID: 5, SenderID: 1}, "Codex", true)
	if !notice.Message.ForSession || notice.Message.ID != 9 || !strings.Contains(notice.Body, "answer_session_question") {
		t.Fatalf("notice = %+v", notice)
	}
	ownCodexThread.Store(nil)
	if err := (codexThreadSink{names: fixedName{}}).OfferRouted(context.Background(), routedItem{ID: 9}, "codex:t", false); err == nil {
		t.Fatal("offered without a known thread")
	}
}

// fakeRoutedInbox is a routed inbox with fixed items and questions.
type fakeRoutedInbox struct {
	items     []routedItem
	questions map[int64]bool
}

// RoutedItems returns the items.
func (inbox fakeRoutedInbox) RoutedItems(context.Context) ([]routedItem, error) {
	return inbox.items, nil
}

// PendingQuestions returns the questions.
func (inbox fakeRoutedInbox) PendingQuestions(context.Context) map[int64]bool { return inbox.questions }

// TestPollOffersOnlyThisWindowsItems offers the item routed to this
// window, as a question, and nothing for another window.
func TestPollOffersOnlyThisWindowsItems(t *testing.T) {
	writer := &recordedLines{}
	inbox := fakeRoutedInbox{items: []routedItem{{ID: 1, TargetSessionID: 3}, {ID: 2, TargetSessionID: 4}}, questions: map[int64]bool{1: true}}
	poller := &sessionOfferPoller{inbox: inbox, sink: watchFileSink{writer: writer, names: fixedName{}}, offered: map[int64]offerKind{}}
	if err := poller.poll(context.Background(), &sessionCredential{ID: 3, ProviderKey: "claude:a"}); err != nil {
		t.Fatal(err)
	}
	if len(writer.lines) != 1 {
		t.Fatalf("lines = %d, want 1", len(writer.lines))
	}
	assertQuestionLine(t, writer.lines[0], "claude:a")
}
