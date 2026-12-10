// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strings"

	socketio "github.com/zishang520/socket.io/clients/socket/v3"
	"github.com/zishang520/socket.io/v3/pkg/types"
)

const autonomousInboxWakeEvent = "relay:inbox-wake"

// connectRelayWakeClient subscribes wake to the agent's authenticated
// private inbox room until ctx ends. Connecting is asynchronous: wake
// reports connected only once the socket's connect event fires.
func connectRelayWakeClient(ctx context.Context, relayURL, token string, wake *relayWake) error {
	client, err := newRelayWakeSocket(relayURL, token)
	if err != nil {
		return err
	}
	if err := registerSocketWakeHandlers(client, wake); err != nil {
		client.Close()
		return err
	}
	client.Connect()
	go closeSocketWakeClient(ctx, client)
	return nil
}

// newRelayWakeSocket creates, without connecting, an authenticated client
// for the relay's Socket.IO endpoint.
func newRelayWakeSocket(relayURL, token string) (*socketio.Socket, error) {
	origin, path, err := socketIOEndpoint(relayURL)
	if err != nil {
		return nil, err
	}
	options := socketio.DefaultOptions()
	configureSocketIOClient(options, path, token)
	client, err := socketio.Connect(origin, options)
	if err != nil {
		return nil, fmt.Errorf("create relay Socket.IO client: %w", err)
	}
	return client, nil
}

// configureSocketIOClient selects authenticated polling with WebSocket upgrade and reconnects.
func configureSocketIOClient(options *socketio.Options, path, token string) {
	options.SetPath(path)
	options.SetAuth(map[string]any{"token": token})
	options.SetForceNew(true)
	options.SetReconnection(true)
	options.SetTransports(types.NewSet(socketio.Polling, socketio.WebSocket))
}

// socketWakeHandlers maps the socket's events to the wake source: connect
// and disconnect change its state, and an inbox wake signals it.
func socketWakeHandlers(wake *relayWake) map[types.EventName]func(...any) {
	return map[types.EventName]func(...any){
		"connect":       func(...any) { wake.setConnected(true) },
		"disconnect":    func(...any) { wake.setConnected(false) },
		"connect_error": func(...any) { wake.setConnected(false) },
		types.EventName(autonomousInboxWakeEvent): func(...any) { wake.signal() },
	}
}

// registerSocketWakeHandlers subscribes the wake source to the socket.
func registerSocketWakeHandlers(client *socketio.Socket, wake *relayWake) error {
	for event, handler := range socketWakeHandlers(wake) {
		if err := client.On(event, handler); err != nil {
			return fmt.Errorf("subscribe to relay Socket.IO event: %w", err)
		}
	}
	return nil
}

// signalAutonomousWake coalesces bursts because the durable inbox is authoritative.
func signalAutonomousWake(wakeups chan<- struct{}) {
	select {
	case wakeups <- struct{}{}:
	default:
	}
}

// closeSocketWakeClient releases the long-lived event connection with its bridge context.
func closeSocketWakeClient(ctx context.Context, client *socketio.Socket) {
	<-ctx.Done()
	client.Close()
}

// socketIOEndpoint validates transport security and returns origin plus Engine.IO path.
func socketIOEndpoint(relayURL string) (string, string, error) {
	parsed, err := url.Parse(strings.TrimSpace(relayURL))
	if err != nil || !validSocketIOURL(parsed) {
		return "", "", fmt.Errorf("relay URL must be absolute HTTP(S), with no credentials or query")
	}
	return parsed.Scheme + "://" + parsed.Host, strings.TrimRight(parsed.Path, "/") + "/socket.io/", nil
}

// validSocketIOURL permits unencrypted transport only to loopback addresses.
func validSocketIOURL(parsed *url.URL) bool {
	if parsed == nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return false
	}
	if parsed.Scheme == "https" {
		return true
	}
	host := parsed.Hostname()
	ip := net.ParseIP(host)
	return host == "localhost" || (ip != nil && ip.IsLoopback())
}
