// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"

	"app/internal/relay/providersession"
	"app/internal/relay/replydelivery"
)

// providerSessionGuard is the [replydelivery.ProviderSessionGuard] adapter.
// It looks up the provider thread the next turn would resume and asks the
// provider's open-session probe whether another process has it open.
type providerSessionGuard struct {
	sessions map[int64]string                 // The bridge's live session map.
	probe    providersession.OpenSessionProbe // Nil when the provider has no reliable marker.
}

// newProviderSessionGuard shares the bridge's session map, so threads
// recorded by earlier turns are checked too.
func newProviderSessionGuard(bridge autonomousBridge) providerSessionGuard {
	return providerSessionGuard{sessions: bridge.sessions, probe: providersession.ProbeForClient(bridge.client)}
}

// SessionOpenElsewhere reports false for a conversation without a provider
// thread (the turn starts a new one) or a provider without a marker. A
// malformed stored thread ID is an error, which the core logs and ignores.
func (guard providerSessionGuard) SessionOpenElsewhere(_ context.Context, message replydelivery.Message) (bool, error) {
	stored := guard.sessions[int64(message.ConversationID)]
	if stored == "" || guard.probe == nil {
		return false, nil
	}
	id, err := providersession.ParseSessionID(stored)
	if err != nil {
		return false, err
	}
	return guard.probe.SessionOpen(id)
}
