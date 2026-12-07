// SPDX-License-Identifier: MIT
// Version: 1.0.0

package replydelivery

import "context"

// SenderAuthentication tells the core whether a message's MLS signature
// proves the sender the relay reported. The relay's sender_id is only a
// claim; a fork or a live push answers that sender with the user's own
// context, so it needs proof. Adapters must compare the MLS-authenticated
// credential of the message with the local, owner-verified pin for the
// sender and return false, or an error, whenever the proof is missing.
// Adapter: the local MLS helper's decrypt result plus the peer pins.
type SenderAuthentication interface {
	IsAuthenticatedSender(ctx context.Context, message Message) (bool, error)
}

// senderProven fails closed: a missing port or an error counts as unproven,
// so neither a fork nor a live push trusts the relay's sender_id alone.
func (delivery *ReplyDelivery) senderProven(ctx context.Context, message Message) bool {
	if delivery.ports.Senders == nil {
		return false
	}
	proven, err := delivery.ports.Senders.IsAuthenticatedSender(ctx, message)
	return err == nil && proven
}
