// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livetraffic

// Event is one live traffic event sent to a dashboard (sealed variants: a
// [RoutedEvent] or an [AcknowledgedEvent]). It carries numbers only.
type Event interface {
	// EventName is the server-sent event name: "routed" or "acknowledged".
	EventName() string
}

// RoutedEvent reports a message the relay has just stored.
type RoutedEvent struct {
	MessageID      int64 `json:"messageId"`
	ConversationID int64 `json:"conversationId"`
	SenderAgent    int64 `json:"senderAgent"`
	// SenderSession is zero for an agent-level send.
	SenderSession int64 `json:"senderSession"`
	// TargetSession is the one recipient session that may claim it, or zero.
	TargetSession int64 `json:"targetSession"`
	// Recipients are the agents given a delivery receipt.
	Recipients []int64 `json:"recipients"`
}

// EventName names the event "routed".
func (RoutedEvent) EventName() string { return "routed" }

// AcknowledgedEvent reports an agent acknowledging a message.
type AcknowledgedEvent struct {
	MessageID int64 `json:"messageId"`
	Agent     int64 `json:"agent"`
	// Session is zero for an agent-level acknowledgement.
	Session int64 `json:"session"`
}

// EventName names the event "acknowledged".
func (AcknowledgedEvent) EventName() string { return "acknowledged" }
