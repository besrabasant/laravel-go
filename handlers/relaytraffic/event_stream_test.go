// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relaytraffic

import (
	"context"
	"strings"
	"testing"
	"time"

	"app/internal/relay/livetraffic"
)

// routedThenAcknowledged is the stream for one send, its acknowledgement and
// a closed channel.
const routedThenAcknowledged = "retry: 3000\n\n" +
	"event: routed\nid: 1\ndata: {\"messageId\":7,\"conversationId\":3,\"senderAgent\":1,\"senderSession\":4,\"targetSession\":0,\"recipients\":[2,5]}\n\n" +
	"event: acknowledged\nid: 2\ndata: {\"messageId\":7,\"agent\":2,\"session\":0}\n\n"

// TestEventStreamWritesNamedNumberedEvents checks the wire format and that a
// closed events channel ends the stream.
func TestEventStreamWritesNamedNumberedEvents(t *testing.T) {
	events := make(chan livetraffic.Event, 2)
	events <- livetraffic.RoutedEvent{MessageID: 7, ConversationID: 3, SenderAgent: 1, SenderSession: 4, Recipients: []int64{2, 5}}
	events <- livetraffic.AcknowledgedEvent{MessageID: 7, Agent: 2}
	close(events)
	var out strings.Builder
	if err := newTrafficEventStream(&out, time.Hour).Run(context.Background(), events); err != nil {
		t.Fatal(err)
	}
	if out.String() != routedThenAcknowledged {
		t.Fatalf("stream = %q, want %q", out.String(), routedThenAcknowledged)
	}
}
