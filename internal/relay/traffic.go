// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relay

import "context"

// TrafficRoute is one committed send as the dashboard draws it: who sent it,
// from which session, and which agents got a delivery receipt. It carries
// numbers only, never ciphertext, names or keys.
type TrafficRoute struct {
	MessageID      int64
	ConversationID int64
	SenderAgent    int64
	// SenderSession is the sending session, or zero for an agent-level send.
	SenderSession int64
	// TargetSession is the one recipient session that may claim the message,
	// or zero when any session of a recipient may.
	TargetSession int64
	// Recipients are the agents given a delivery receipt.
	Recipients []int64
}

// TrafficAck is one committed acknowledgement of a message by an agent.
type TrafficAck struct {
	MessageID int64
	Agent     int64
	// Session is the acknowledging session, or zero for an agent-level one.
	Session int64
}

// TrafficObserver is the driven port (observer pattern) told about each
// committed send and acknowledgement, after the store has committed. Like
// [ActivityObserver] it is a best-effort hint: an implementation must return
// quickly and can never fail the mutation.
type TrafficObserver interface {
	MessageRouted(ctx context.Context, route TrafficRoute)
	MessageAcknowledged(ctx context.Context, ack TrafficAck)
}

// UseTrafficObserver registers the observer told about committed sends and
// acknowledgements; nil disables the notices.
func (s *Service) UseTrafficObserver(observer TrafficObserver) *Service {
	s.traffic = observer
	return s
}

// reportRouted tells the traffic observer, when one is set, about a stored
// message and the agents that received it.
func (s *Service) reportRouted(ctx context.Context, message Message, recipients []int64) {
	if s.traffic != nil {
		s.traffic.MessageRouted(ctx, routeOf(message, recipients))
	}
}

// acknowledged reports a finished acknowledgement: the activity notice and,
// on success, the acknowledgement itself. It returns err unchanged.
func (s *Service) acknowledged(ctx context.Context, ack TrafficAck, err error) error {
	if err == nil && s.traffic != nil {
		s.traffic.MessageAcknowledged(ctx, ack)
	}
	return s.observed(ctx, ActivityMessageAcknowledged, err)
}

// routeOf describes a stored message's route.
func routeOf(message Message, recipients []int64) TrafficRoute {
	return TrafficRoute{
		MessageID: message.ID, ConversationID: message.ConversationID, SenderAgent: message.SenderID,
		SenderSession: idOrZero(message.SenderSessionID), TargetSession: idOrZero(message.TargetSessionID),
		Recipients: recipients,
	}
}

// idOrZero reads an optional identifier, zero when absent.
func idOrZero(id *int64) int64 {
	if id == nil {
		return 0
	}
	return *id
}
