// SPDX-License-Identifier: MIT
// Version: 1.0.0

package wake

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	client "github.com/zishang520/socket.io/clients/socket/v3"
	"github.com/zishang520/socket.io/v3/pkg/types"

	"app/internal/relay"
)

// testAuthenticator accepts one secret to exercise the production handshake path. */
type testAuthenticator struct{}

// Authenticate binds the known test token to one stable relay identity. */
func (testAuthenticator) Authenticate(_ context.Context, token string) (relay.Agent, error) {
	if token != "valid-test-token" {
		return relay.Agent{}, relay.ErrForbidden
	}
	return relay.Agent{ID: 17, Name: "test-agent"}, nil
}

// TestSocketIOWakeReachesAuthenticatedAgent validates live Socket.IO delivery. */
func TestSocketIOWakeReachesAuthenticatedAgent(t *testing.T) {
	hub, server := startTestSocketIOHub(t)
	wakeup := connectTestSocketIOClient(t, server.URL, "valid-test-token")
	if err := hub.NotifyAgent(context.Background(), 17); err != nil {
		t.Fatalf("notify authenticated agent: %v", err)
	}
	select {
	case <-wakeup:
	case <-time.After(3 * time.Second):
		t.Fatal("Socket.IO inbox wake was not delivered")
	}
}

// startTestSocketIOHub runs the real Socket.IO handler with deterministic token auth. */
func startTestSocketIOHub(t *testing.T) (*SocketIOHub, *httptest.Server) {
	t.Helper()
	hub := NewSocketIOHub(context.Background())
	hub.SetAuthenticator(testAuthenticator{})
	server := httptest.NewServer(hub.Handler())
	t.Cleanup(func() { server.Close() })
	t.Cleanup(func() { hub.server.Close(nil) })
	return hub, server
}

// connectTestSocketIOClient waits for an authenticated Socket.IO client to join its room. */
func connectTestSocketIOClient(t *testing.T, endpoint, token string) <-chan struct{} {
	t.Helper()
	wakeup := make(chan struct{}, 1)
	connected := make(chan struct{}, 1)
	clientSocket := newTestSocketIOClient(t, endpoint, token)
	registerTestSocketIOEvents(t, clientSocket, wakeup, connected)
	clientSocket.Connect()
	waitForTestSocketIOConnection(t, connected)
	return wakeup
}

// newTestSocketIOClient configures the same authentication and supported transports as the agent bridge. */
func newTestSocketIOClient(t *testing.T, endpoint, token string) *client.Socket {
	t.Helper()
	options := client.DefaultOptions()
	options.SetAuth(map[string]any{"token": token})
	options.SetForceNew(true)
	options.SetTransports(types.NewSet(client.Polling, client.WebSocket))
	socketClient, err := client.Connect(endpoint, options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { socketClient.Close() })
	return socketClient
}

// registerTestSocketIOEvents observes connection and wake events without message payloads. */
func registerTestSocketIOEvents(t *testing.T, socketClient *client.Socket, wakeup chan<- struct{}, connected chan<- struct{}) {
	t.Helper()
	if err := socketClient.On("connect", func(...any) { signalTestSocketIOEvent(connected) }); err != nil {
		t.Fatal(err)
	}
	if err := socketClient.On(inboxWakeEvent, func(...any) { signalTestSocketIOEvent(wakeup) }); err != nil {
		t.Fatal(err)
	}
}

// waitForTestSocketIOConnection bounds handshake waits to keep transport failures actionable. */
func waitForTestSocketIOConnection(t *testing.T, connected <-chan struct{}) {
	t.Helper()
	select {
	case <-connected:
	case <-time.After(3 * time.Second):
		t.Fatal("Socket.IO client did not connect")
	}
}

// TestSocketIORejectsInvalidAgentCredentials verifies wake subscriptions fail closed. */
func TestSocketIORejectsInvalidAgentCredentials(t *testing.T) {
	_, server := startTestSocketIOHub(t)
	clientSocket := newTestSocketIOClient(t, server.URL, "invalid-test-token")
	rejected := make(chan struct{}, 1)
	if err := clientSocket.On("connect_error", func(...any) { signalTestSocketIOEvent(rejected) }); err != nil {
		t.Fatal(err)
	}
	clientSocket.Connect()
	waitForTestSocketIORejection(t, rejected)
}

// waitForTestSocketIORejection ensures invalid credentials never establish a namespace session. */
func waitForTestSocketIORejection(t *testing.T, rejected <-chan struct{}) {
	t.Helper()
	select {
	case <-rejected:
	case <-time.After(3 * time.Second):
		t.Fatal("invalid Socket.IO credentials were not rejected")
	}
}

// signalTestSocketIOEvent makes repeated reconnect notifications safe in tests. */
func signalTestSocketIOEvent(event chan<- struct{}) {
	select {
	case event <- struct{}{}:
	default:
	}
}
