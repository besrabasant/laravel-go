// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livetraffic

import (
	"reflect"
	"testing"
	"time"

	"app/internal/relay"
)

// TestHubSendsEachEventToEveryViewer fans a send and an acknowledgement out
// to two open streams, in order.
func TestHubSendsEachEventToEveryViewer(t *testing.T) {
	hub := startHub(t)
	first, second := subscribe(t, hub), subscribe(t, hub)
	hub.MessageRouted(t.Context(), relay.TrafficRoute{MessageID: 7, ConversationID: 3, SenderAgent: 1, TargetSession: 9, Recipients: []int64{2}})
	hub.MessageAcknowledged(t.Context(), relay.TrafficAck{MessageID: 7, Agent: 2, Session: 9})
	routed := RoutedEvent{MessageID: 7, ConversationID: 3, SenderAgent: 1, TargetSession: 9, Recipients: []int64{2}}
	acknowledged := AcknowledgedEvent{MessageID: 7, Agent: 2, Session: 9}
	for _, subscription := range []*Subscription{first, second} {
		expectEvent(t, subscription, routed)
		expectEvent(t, subscription, acknowledged)
	}
}

// TestClosedSubscriptionEndsItsStream closes the events channel and leaves
// the other viewers served.
func TestClosedSubscriptionEndsItsStream(t *testing.T) {
	hub := startHub(t)
	closed, open := subscribe(t, hub), subscribe(t, hub)
	closed.Close()
	expectClosed(t, closed)
	hub.MessageAcknowledged(t.Context(), relay.TrafficAck{MessageID: 1, Agent: 2})
	expectEvent(t, open, AcknowledgedEvent{MessageID: 1, Agent: 2})
}

// TestSlowViewerKeepsTheNewestEvents drops the oldest buffered event when
// the stream falls behind, without blocking.
func TestSlowViewerKeepsTheNewestEvents(t *testing.T) {
	viewer := newViewerActor(2)
	for id := int64(1); id <= 3; id++ {
		viewer.offer(AcknowledgedEvent{MessageID: id})
	}
	if first, second := <-viewer.out, <-viewer.out; first != (AcknowledgedEvent{MessageID: 2}) || second != (AcknowledgedEvent{MessageID: 3}) {
		t.Fatalf("buffered = %v, %v, want messages 2 and 3", first, second)
	}
}

// startHub starts a hub whose actor system stops when the test ends.
func startHub(t *testing.T) *Hub {
	t.Helper()
	hub, err := NewLiveTrafficHub(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return hub
}

// subscribe opens a viewer that is closed when the test ends.
func subscribe(t *testing.T, hub *Hub) *Subscription {
	t.Helper()
	subscription, err := hub.Subscribe(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(subscription.Close)
	return subscription
}

// expectEvent requires want as the subscription's next event within a second.
func expectEvent(t *testing.T, subscription *Subscription, want Event) {
	t.Helper()
	select {
	case got := <-subscription.Events():
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("event = %#v, want %#v", got, want)
		}
	case <-time.After(time.Second):
		t.Fatalf("no event, want %#v", want)
	}
}

// expectClosed requires the events channel to close within a second.
func expectClosed(t *testing.T, subscription *Subscription) {
	t.Helper()
	select {
	case event, open := <-subscription.Events():
		if open {
			t.Fatalf("event %#v after close", event)
		}
	case <-time.After(time.Second):
		t.Fatal("stream still open after close")
	}
}
