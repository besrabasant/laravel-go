// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"encoding/json"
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
	poller := &sessionOfferPoller{writer: writer, names: fixedName{}, offered: map[int64]offerKind{}}
	item := routedItem{ID: 9, ConversationID: 5, SenderID: 1, TargetSessionID: 3}
	for _, question := range []bool{false, false, true, true} {
		if err := poller.offerOnce(item, "claude:a", question); err != nil {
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
