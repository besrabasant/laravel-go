// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livetraffic

import (
	"google.golang.org/protobuf/proto"

	"app/internal/relay"
	"app/internal/relay/livetraffic/trafficpb"
)

// routedMessage turns a relay route into the actors' message.
func routedMessage(route relay.TrafficRoute) *trafficpb.Routed {
	return &trafficpb.Routed{
		MessageId: route.MessageID, ConversationId: route.ConversationID, SenderAgent: route.SenderAgent,
		SenderSession: route.SenderSession, TargetSession: route.TargetSession, Recipients: route.Recipients,
	}
}

// acknowledgedMessage turns a relay acknowledgement into the actors' message.
func acknowledgedMessage(ack relay.TrafficAck) *trafficpb.Acknowledged {
	return &trafficpb.Acknowledged{MessageId: ack.MessageID, Agent: ack.Agent, Session: ack.Session}
}

// eventOf turns an actor message into a dashboard event; ok is false for
// any other message.
func eventOf(message proto.Message) (event Event, ok bool) {
	switch m := message.(type) {
	case *trafficpb.Routed:
		return RoutedEvent{
			MessageID: m.GetMessageId(), ConversationID: m.GetConversationId(), SenderAgent: m.GetSenderAgent(),
			SenderSession: m.GetSenderSession(), TargetSession: m.GetTargetSession(), Recipients: m.GetRecipients(),
		}, true
	case *trafficpb.Acknowledged:
		return AcknowledgedEvent{MessageID: m.GetMessageId(), Agent: m.GetAgent(), Session: m.GetSession()}, true
	}
	return nil, false
}
