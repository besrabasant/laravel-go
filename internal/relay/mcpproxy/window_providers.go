// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import "app/internal/relay"

// windowProvider (strategy) is what one agent client needs for per-window
// sessions: how to name its window to the relay, and how to tell that
// window about a message routed to it. Each client registers its adapter
// in its own file; supporting a new client (for example Kilo Code or Kimi
// Code) means adding one such file, with no change to the code here or to
// the delivery core.
type windowProvider interface {
	// SessionKey names the window the bridge serves.
	SessionKey() providerSessionKey
	// OfferSink tells that window about routed messages, or is nil when the
	// client has no per-window channel.
	OfferSink(bridge autonomousBridge) routedOfferSink
}

// windowProviders holds the registered providers by client.
var windowProviders = map[relay.AgentClient]windowProvider{}

// registerWindowProvider adds a client's provider; called from init.
func registerWindowProvider(client relay.AgentClient, provider windowProvider) {
	windowProviders[client] = provider
}

// sessionKeyOf is the client's session key, nil for a client without one.
func sessionKeyOf(client relay.AgentClient) providerSessionKey {
	if provider, ok := windowProviders[client]; ok {
		return provider.SessionKey()
	}
	return nil
}

// routedOfferSinkFor is the bridge client's window channel, or nil.
func routedOfferSinkFor(bridge autonomousBridge) routedOfferSink {
	if provider, ok := windowProviders[bridge.client]; ok {
		return provider.OfferSink(bridge)
	}
	return nil
}
