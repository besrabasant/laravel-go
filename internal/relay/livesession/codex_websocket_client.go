// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/gorilla/websocket"
)

// appServerHandshakeTimeout bounds the WebSocket upgrade on the socket.
const appServerHandshakeTimeout = 10 * time.Second

// appServerReadLimit caps one incoming message. The replies the relay reads
// are a few KiB; a larger message ends the session instead of being
// buffered.
const appServerReadLimit = 1 << 20

// appServerRequest is one outgoing message. Codex's JSON-RPC omits the
// "jsonrpc" member; a notification has no id.
type appServerRequest struct {
	ID     *int64 `json:"id,omitempty"`
	Method string `json:"method"`
	Params any    `json:"params,omitempty"`
}

// appServerReply is any incoming message. Server notifications and server
// requests carry a method and are skipped while waiting for a response.
type appServerReply struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// WebSocketAppServerDialer speaks to the Codex app-server daemon, which
// serves JSON-RPC over WebSocket on its Unix control socket.
type WebSocketAppServerDialer struct{}

// Dial upgrades a Unix-socket connection to a WebSocket after confirming
// the daemon runs as the current user.
func (WebSocketAppServerDialer) Dial(ctx context.Context, socketPath string) (AppServerConnection, error) {
	dialer := websocket.Dialer{HandshakeTimeout: appServerHandshakeTimeout, NetDialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return dialOwnUserSocket(ctx, socketPath)
	}}
	conn, response, err := dialer.DialContext(ctx, "ws://localhost/", nil)
	if response != nil && response.Body != nil {
		_ = response.Body.Close()
	}
	if err != nil {
		return nil, err
	}
	conn.SetReadLimit(appServerReadLimit)
	return &webSocketAppServerConnection{conn: conn}, nil
}

// dialOwnUserSocket connects to socketPath and, on Linux, refuses a peer
// whose SO_PEERCRED user is not the current effective user.
func dialOwnUserSocket(ctx context.Context, socketPath string) (net.Conn, error) {
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", socketPath)
	if err != nil {
		return nil, err
	}
	if err := checkPeerCredentials(conn); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("Codex app-server peer: %w", err)
	}
	return conn, nil
}

// webSocketAppServerConnection is one app-server session. It is used by one
// offer at a time and is not safe for concurrent use.
type webSocketAppServerConnection struct {
	conn   *websocket.Conn
	nextID int64
}

// Call sends a request and waits for its response, skipping other messages.
func (connection *webSocketAppServerConnection) Call(ctx context.Context, method string, params, result any) error {
	connection.nextID++
	id := connection.nextID
	if err := connection.write(ctx, appServerRequest{ID: &id, Method: method, Params: params}); err != nil {
		return err
	}
	reply, err := connection.awaitReply(ctx, strconv.FormatInt(id, 10))
	if err != nil {
		return err
	}
	return reply.decode(method, result)
}

// AppServerError is a JSON-RPC error reply: the daemon rejected the request.
// It keeps the method, code, and a recognised reason only; the daemon's
// message text can quote thread content, so it is never kept or logged.
type AppServerError struct {
	Method string
	Code   int
	Reason AppServerErrorReason
}

// Error names the method and code.
func (err AppServerError) Error() string {
	return fmt.Sprintf("%s rejected by the Codex app-server (code %d)", err.Method, err.Code)
}

// decode turns a JSON-RPC error into an [AppServerError] and otherwise
// decodes the result into result, when the caller wants it.
func (reply appServerReply) decode(method string, result any) error {
	if reply.Error != nil {
		return AppServerError{Method: method, Code: reply.Error.Code, Reason: classifyAppServerError(reply.Error.Message)}
	}
	if result == nil || len(reply.Result) == 0 {
		return nil
	}
	return json.Unmarshal(reply.Result, result)
}

// Notify sends a notification.
func (connection *webSocketAppServerConnection) Notify(ctx context.Context, method string, params any) error {
	return connection.write(ctx, appServerRequest{Method: method, Params: params})
}

// Close closes the WebSocket.
func (connection *webSocketAppServerConnection) Close() error {
	return connection.conn.Close()
}

// write sends one JSON message within the context deadline.
func (connection *webSocketAppServerConnection) write(ctx context.Context, request appServerRequest) error {
	deadline, _ := ctx.Deadline()
	if err := connection.conn.SetWriteDeadline(deadline); err != nil {
		return err
	}
	return connection.conn.WriteJSON(request)
}

// awaitReply reads until the response with the given ID arrives.
func (connection *webSocketAppServerConnection) awaitReply(ctx context.Context, id string) (appServerReply, error) {
	deadline, _ := ctx.Deadline()
	if err := connection.conn.SetReadDeadline(deadline); err != nil {
		return appServerReply{}, err
	}
	for {
		var reply appServerReply
		if err := connection.conn.ReadJSON(&reply); err != nil {
			return appServerReply{}, errors.Join(errors.New("read Codex app-server reply"), err)
		}
		if reply.Method == "" && string(reply.ID) == id {
			return reply, nil
		}
	}
}
