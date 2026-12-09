// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
)

// routedOfferSink tells one window that the relay routed a message (or a
// question for its user) to it. It carries identifiers only, never the
// message text, which the window reads through its relay tools.
type routedOfferSink interface {
	OfferRouted(ctx context.Context, item routedItem, providerKey string, question bool) error
}
