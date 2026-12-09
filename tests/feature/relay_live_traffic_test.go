// SPDX-License-Identifier: MIT
// Version: 1.0.0

package feature_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"app/internal/relay"
	"app/internal/relay/livetraffic"
	"app/services"
	"app/tests"
)

// trafficRecorder is a fake [relay.TrafficObserver] that keeps every notice.
type trafficRecorder struct {
	routes []relay.TrafficRoute
	acks   []relay.TrafficAck
}

// MessageRouted records route.
func (r *trafficRecorder) MessageRouted(_ context.Context, route relay.TrafficRoute) {
	r.routes = append(r.routes, route)
}

// MessageAcknowledged records ack.
func (r *trafficRecorder) MessageAcknowledged(_ context.Context, ack relay.TrafficAck) {
	r.acks = append(r.acks, ack)
}

// TestRelayReportsEachCommittedSendAndAcknowledgement reports a targeted send
// with its sessions and recipient, the session's acknowledgement, and nothing
// for an acknowledgement the store refused.
func TestRelayReportsEachCommittedSendAndAcknowledgement(t *testing.T) {
	f := newSessionFixture(t)
	recorder := &trafficRecorder{}
	f.service.UseTrafficObserver(recorder)
	message := f.send(t, "traffic-1", relay.Route{TargetSession: f.windowA.ID})
	must(t, f.service.AcknowledgeAsSession(f.ctx, f.receiver.ID, f.windowA.ID, message.ID))
	if err := f.service.Acknowledge(f.ctx, f.receiver.ID, message.ID+1000); err == nil {
		t.Fatal("acknowledging an unknown message succeeded")
	}
	wantRoute := relay.TrafficRoute{MessageID: message.ID, ConversationID: f.conversation.ID, SenderAgent: f.sender.ID,
		TargetSession: f.windowA.ID, Recipients: []int64{f.receiver.ID}}
	wantAck := relay.TrafficAck{MessageID: message.ID, Agent: f.receiver.ID, Session: f.windowA.ID}
	if !reflect.DeepEqual(recorder.routes, []relay.TrafficRoute{wantRoute}) || !reflect.DeepEqual(recorder.acks, []relay.TrafficAck{wantAck}) {
		t.Fatalf("traffic = %+v %+v, want %+v %+v", recorder.routes, recorder.acks, wantRoute, wantAck)
	}
}

// TestApplicationPushesSendsToTrafficViewers checks the wiring: a message
// sent through the application's relay reaches an open traffic viewer.
func TestApplicationPushesSendsToTrafficViewers(t *testing.T) {
	ctx := tests.NewTestClient(t).Context()
	subscription, err := services.From(ctx).LiveTraffic.Subscribe(ctx)
	must(t, err)
	defer subscription.Close()
	sendOneMessage(t, ctx)
	select {
	case event := <-subscription.Events():
		if routed, ok := event.(livetraffic.RoutedEvent); !ok || len(routed.Recipients) != 1 {
			t.Fatalf("event = %#v, want one routed message", event)
		}
	case <-time.After(time.Second):
		t.Fatal("no traffic event after a send")
	}
}

// TestTrafficStreamRejectsNonLoopbackClients keeps the stream local.
func TestTrafficStreamRejectsNonLoopbackClients(t *testing.T) {
	tests.NewTestClient(t).WithIP("203.0.113.7").Get("/relay/traffic/stream").AssertNotFound()
}
