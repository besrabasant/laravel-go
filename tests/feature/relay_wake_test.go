// SPDX-License-Identifier: MIT
// Version: 1.0.0

package feature_test

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	client "github.com/zishang520/socket.io/clients/socket/v3"
	"github.com/zishang520/socket.io/v3/pkg/types"

	"app/internal/relay"
	"app/services"
	"app/tests"
)

// TestDurableRelayMessageWakesTheRecipient verifies committed sends wake connected agent bridges. */
func TestDurableRelayMessageWakesTheRecipient(t *testing.T) {
	clientApp := tests.NewTestClient(t)
	appServices := services.From(clientApp.Context())
	sender, receiver, conversation := createWakeTestConversation(t, clientApp.Context(), appServices.Relay)
	server := httptest.NewServer(appServices.SocketIO)
	t.Cleanup(server.Close)
	wakeEvents := connectWakeTestRecipient(t, server.URL, receiver.Secret)
	if _, err := appServices.Relay.SendEncryptedMessage(clientApp.Context(), sender.ID, conversation.ID, "wake-test-1", "AAH+fw=="); err != nil {
		t.Fatalf("store encrypted test message: %v", err)
	}
	assertWakeEventContainsNoPayload(t, wakeEvents)
}

// createWakeTestConversation provisions two peers and one direct conversation in the app database. */
func createWakeTestConversation(t *testing.T, ctx context.Context, service *relay.Service) (relay.Agent, relay.IssuedToken, relay.Conversation) {
	t.Helper()
	sender, _, err := service.CreateAgent(ctx, "Wake sender")
	if err != nil {
		t.Fatal(err)
	}
	receiver, token, err := service.CreateAgent(ctx, "Wake receiver")
	if err != nil {
		t.Fatal(err)
	}
	conversation, err := service.CreateConversation(ctx, sender.ID, relay.DirectConversation, "", []int64{receiver.ID})
	if err != nil {
		t.Fatal(err)
	}
	return sender, token, conversation
}

// connectWakeTestRecipient authenticates and waits until the recipient's private room is joined. */
func connectWakeTestRecipient(t *testing.T, endpoint, token string) <-chan []any {
	t.Helper()
	clientSocket, err := newWakeTestSocket(endpoint, token)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { clientSocket.Close() })
	wakeEvents, connected := registerWakeTestSocket(t, clientSocket)
	clientSocket.Connect()
	waitForWakeTestSocket(t, connected)
	return wakeEvents
}

// newWakeTestSocket uses token handshake auth and both supported Engine.IO transports. */
func newWakeTestSocket(endpoint, token string) (*client.Socket, error) {
	options := client.DefaultOptions()
	options.SetAuth(map[string]any{"token": token})
	options.SetForceNew(true)
	options.SetTransports(types.NewSet(client.Polling, client.WebSocket))
	return client.Connect(endpoint, options)
}

// registerWakeTestSocket captures empty inbox wake events from the real application hub. */
func registerWakeTestSocket(t *testing.T, clientSocket *client.Socket) (<-chan []any, <-chan struct{}) {
	t.Helper()
	wakeEvents := make(chan []any, 1)
	connected := make(chan struct{}, 1)
	if err := clientSocket.On("relay:inbox-wake", func(args ...any) { wakeEvents <- args }); err != nil {
		t.Fatal(err)
	}
	if err := clientSocket.On("connect", func(...any) { connected <- struct{}{} }); err != nil {
		t.Fatal(err)
	}
	return wakeEvents, connected
}

// waitForWakeTestSocket bounds authenticated Socket.IO setup in the live app test. */
func waitForWakeTestSocket(t *testing.T, connected <-chan struct{}) {
	t.Helper()
	select {
	case <-connected:
	case <-time.After(3 * time.Second):
		t.Fatal("recipient Socket.IO bridge did not connect")
	}
}

// assertWakeEventContainsNoPayload confirms sockets receive a wake-only hint after SQL commit. */
func assertWakeEventContainsNoPayload(t *testing.T, wakeEvents <-chan []any) {
	t.Helper()
	select {
	case args := <-wakeEvents:
		if len(args) != 0 {
			t.Fatalf("Socket.IO wake included payload: %v", args)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("durable relay send did not wake its recipient")
	}
}
