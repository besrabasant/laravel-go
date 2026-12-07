// SPDX-License-Identifier: MIT
// Version: 1.0.0

package wake

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	client "github.com/zishang520/socket.io/clients/socket/v3"
	"github.com/zishang520/socket.io/v3/pkg/types"

	"app/internal/relay"
)

// testAuthenticator accepts one secret to exercise the production handshake path.
type testAuthenticator struct{}

// Authenticate binds the known test token to one stable relay identity.
func (testAuthenticator) Authenticate(_ context.Context, token string) (relay.Agent, error) {
	if token != "valid-test-token" {
		return relay.Agent{}, relay.ErrForbidden
	}
	return relay.Agent{ID: 17, Name: "test-agent"}, nil
}

// TestSocketIOWakeReachesAuthenticatedAgent validates live Socket.IO delivery.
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

// TestSocketIOWakeCrossesRelayInstances verifies Redis-backed room fan-out across relay nodes.
func TestSocketIOWakeCrossesRelayInstances(t *testing.T) {
	redisServer := miniredis.RunT(t)
	redisURL := "redis://" + redisServer.Addr()
	firstHub := startRedisTestHub(t, redisURL)
	secondHub := startRedisTestHub(t, redisURL)
	wakeup := connectTestSocketIOClient(t, startTestHTTPServer(t, firstHub).URL, "valid-test-token")
	waitForRedisAdapterSubscriptions(t, redisServer)
	if err := secondHub.NotifyAgent(context.Background(), 17); err != nil {
		t.Fatalf("notify recipient connected to peer relay instance: %v", err)
	}
	waitForTestWakeEvent(t, wakeup)
}

// TestSocketIOHubRejectsUnavailableSharedRedis prevents silent single-node fallback after opt-in.
func TestSocketIOHubRejectsUnavailableSharedRedis(t *testing.T) {
	redisServer := miniredis.RunT(t)
	redisURL := "redis://" + redisServer.Addr()
	redisServer.Close()
	if _, err := NewSocketIOHub(context.Background(), redisURL); err == nil {
		t.Fatal("configured but unavailable shared Redis adapter was silently accepted")
	}
}

// startRedisTestHub configures one live hub against the test Redis Pub/Sub server.
func startRedisTestHub(t *testing.T, redisURL string) *SocketIOHub {
	t.Helper()
	hub, err := NewSocketIOHub(context.Background(), redisURL)
	if err != nil {
		t.Fatalf("create Redis-backed Socket.IO hub: %v", err)
	}
	hub.SetAuthenticator(testAuthenticator{})
	t.Cleanup(func() { _ = hub.Close() })
	return hub
}

// startTestHTTPServer mounts one hub while registering deterministic listener cleanup.
func startTestHTTPServer(t *testing.T, hub *SocketIOHub) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(hub.Handler())
	t.Cleanup(server.Close)
	return server
}

// waitForRedisAdapterSubscriptions ensures both adapter nodes are ready before cross-node emission.
func waitForRedisAdapterSubscriptions(t *testing.T, redisServer *miniredis.Miniredis) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for redisServer.PubSubNumPat() < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if redisServer.PubSubNumPat() < 2 {
		t.Fatal("both Socket.IO instances did not subscribe to Redis Pub/Sub")
	}
}

// waitForTestWakeEvent bounds cross-instance event delivery without introducing sleeps.
func waitForTestWakeEvent(t *testing.T, wakeup <-chan struct{}) {
	t.Helper()
	select {
	case <-wakeup:
	case <-time.After(3 * time.Second):
		t.Fatal("Socket.IO wake did not cross relay instances")
	}
}

// startTestSocketIOHub runs the real Socket.IO handler with deterministic token auth.
func startTestSocketIOHub(t *testing.T) (*SocketIOHub, *httptest.Server) {
	t.Helper()
	hub, err := NewSocketIOHub(context.Background(), "")
	if err != nil {
		t.Fatalf("create Socket.IO hub: %v", err)
	}
	hub.SetAuthenticator(testAuthenticator{})
	server := startTestHTTPServer(t, hub)
	t.Cleanup(func() { _ = hub.Close() })
	return hub, server
}

// connectTestSocketIOClient waits for an authenticated Socket.IO client to join its room.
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

// newTestSocketIOClient configures the same authentication and supported transports as the agent bridge.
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

// registerTestSocketIOEvents observes connection and wake events without message payloads.
func registerTestSocketIOEvents(t *testing.T, socketClient *client.Socket, wakeup chan<- struct{}, connected chan<- struct{}) {
	t.Helper()
	if err := socketClient.On("connect", func(...any) { signalTestSocketIOEvent(connected) }); err != nil {
		t.Fatal(err)
	}
	if err := socketClient.On(inboxWakeEvent, func(...any) { signalTestSocketIOEvent(wakeup) }); err != nil {
		t.Fatal(err)
	}
}

// waitForTestSocketIOConnection bounds handshake waits to keep transport failures actionable.
func waitForTestSocketIOConnection(t *testing.T, connected <-chan struct{}) {
	t.Helper()
	select {
	case <-connected:
	case <-time.After(3 * time.Second):
		t.Fatal("Socket.IO client did not connect")
	}
}

// TestSocketIORejectsInvalidAgentCredentials verifies wake subscriptions fail closed.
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

// waitForTestSocketIORejection ensures invalid credentials never establish a namespace session.
func waitForTestSocketIORejection(t *testing.T, rejected <-chan struct{}) {
	t.Helper()
	select {
	case <-rejected:
	case <-time.After(3 * time.Second):
		t.Fatal("invalid Socket.IO credentials were not rejected")
	}
}

// signalTestSocketIOEvent makes repeated reconnect notifications safe in tests.
func signalTestSocketIOEvent(event chan<- struct{}) {
	select {
	case event <- struct{}{}:
	default:
	}
}
