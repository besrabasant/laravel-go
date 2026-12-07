// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Package wake publishes best-effort, authenticated inbox wake signals over Socket.IO.
package wake

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	engine "github.com/zishang520/socket.io/servers/engine/v3"
	"github.com/zishang520/socket.io/servers/socket/v3"
	"github.com/zishang520/socket.io/v3/pkg/types"

	"app/internal/relay"
)

const inboxWakeEvent = "relay:inbox-wake"

// Authenticator validates the same bearer token used by the relay MCP endpoint.
type Authenticator interface {
	Authenticate(context.Context, string) (relay.Agent, error)
}

// SocketIOHub authenticates clients and signals their durable inbox rooms.
type SocketIOHub struct {
	server *socket.Server
	// authenticator validates the host-scoped bearer token before room membership.
	authenticator Authenticator
	// baseContext carries Laravel's app scope into asynchronous handshakes.
	baseContext context.Context
	// redisClose releases the adapter connection when shared fan-out is configured.
	redisClose func() error
}

// NewSocketIOHub builds a Socket.IO handler and enables Redis fan-out when redisURL is configured.
func NewSocketIOHub(baseContext context.Context, redisURL string) (*SocketIOHub, error) {
	options := socket.DefaultServerOptions()
	options.SetServeClient(false)
	options.SetTransports(types.NewSet[engine.TransportCtor](engine.Polling, engine.WebSocket))
	closeRedis, err := configureSharedSocketIOAdapter(baseContext, options, redisURL)
	if err != nil {
		return nil, err
	}
	server := socket.NewServer(nil, options)
	hub := &SocketIOHub{server: server, baseContext: baseContext, redisClose: closeRedis}
	server.Use(hub.authenticateSocket)
	if err := server.On("connection", hub.joinAgentRoom); err != nil {
		panic(fmt.Errorf("register authenticated Socket.IO room handler: %w", err))
	}
	return hub, nil
}

// SetAuthenticator binds relay token validation before the handler is exposed; nil credentials fail closed.
func (hub *SocketIOHub) SetAuthenticator(authenticator Authenticator) {
	hub.authenticator = authenticator
}

// Handler returns the Socket.IO endpoint mounted alongside MCP.
func (hub *SocketIOHub) Handler() http.Handler {
	return hub.server.ServeHandler(nil)
}

// Close stops Socket.IO clients and releases the optional shared Redis adapter connection.
func (hub *SocketIOHub) Close() error {
	closed := make(chan error, 1)
	hub.server.Close(func(err error) { closed <- err })
	serverError := <-closed
	if hub.redisClose == nil {
		return serverError
	}
	return errors.Join(serverError, hub.redisClose())
}

// NotifyAgent asks one connected agent to reconcile its durable inbox.
func (hub *SocketIOHub) NotifyAgent(ctx context.Context, agentID int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return emitInboxWake(hub.server, agentID)
}

// emitInboxWake sends an empty event so notification packets contain no message metadata.
func emitInboxWake(server *socket.Server, agentID int64) error {
	if agentID <= 0 {
		return fmt.Errorf("agent ID must be positive")
	}
	return server.To(socket.Room(agentRoom(agentID))).Emit(inboxWakeEvent)
}

// agentRoom creates an unguessable-by-client routing scope from the authenticated identity.
func agentRoom(agentID int64) string {
	return "agent:" + strconv.FormatInt(agentID, 10)
}

// authenticateSocket rejects connections without a valid relay bearer credential.
func (hub *SocketIOHub) authenticateSocket(client *socket.Socket, next func(*socket.ExtendedError)) {
	token, ok := handshakeToken(client)
	if !ok || hub.authenticator == nil {
		next(socket.NewExtendedError("unauthorized", nil))
		return
	}
	ctx, cancel := context.WithTimeout(hub.baseContext, 5*time.Second)
	defer cancel()
	agent, err := hub.authenticator.Authenticate(ctx, token)
	if err != nil {
		if !errors.Is(err, relay.ErrForbidden) {
			slog.ErrorContext(ctx, "authenticate relay Socket.IO client", "error", err)
		}
		next(socket.NewExtendedError("unauthorized", nil))
		return
	}
	client.SetData(agent.ID)
	next(nil)
}

// handshakeToken reads credentials from Socket.IO auth data, never URL query parameters.
func handshakeToken(client *socket.Socket) (string, bool) {
	token, ok := client.Handshake().Auth["token"].(string)
	return token, ok && token != ""
}

// joinAgentRoom binds the authenticated socket to only its own wake channel.
func (hub *SocketIOHub) joinAgentRoom(arguments ...any) {
	if len(arguments) == 0 {
		return
	}
	client, ok := arguments[0].(*socket.Socket)
	if !ok {
		return
	}
	agentID, ok := client.Data().(int64)
	if ok && agentID > 0 {
		client.Join(socket.Room(agentRoom(agentID)))
	}
}
