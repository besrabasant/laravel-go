// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Package bridgeupgrade moves a running MCP bridge onto a newly installed
// binary without the agent reconnecting. On Linux the bridge replaces its
// own process image ([InPlaceUpgrade]): the new image keeps the PID and the
// agent's stdin and stdout ([StdioTransport]), replays the saved handshake
// into its own server and reads the input the old image had not processed.
// Where that is not possible the old process starts the new binary as its
// child, replays the handshake to it and then forwards every message
// between the agent and the child ([Connection.HandOver]).
package bridgeupgrade

import (
	"context"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Connection wraps the agent's MCP connection. Until it is handed over it
// passes messages to the local server and records the handshake and the
// requests still waiting for an answer; afterwards it forwards everything
// to the child.
type Connection struct {
	mcp.Connection
	session *sessionTracker
	mu      sync.Mutex
	child   mcp.Connection
}

// NewConnection wraps base.
func NewConnection(base mcp.Connection) *Connection {
	return &Connection{Connection: base, session: newSessionTracker()}
}

// Read returns the agent's next message for the local server, or forwards
// it to the child once handed over.
func (conn *Connection) Read(ctx context.Context) (jsonrpc.Message, error) {
	for {
		message, err := conn.Connection.Read(ctx)
		if err != nil {
			return nil, err
		}
		child := conn.handedTo()
		if child == nil {
			conn.session.received(message)
			return message, nil
		}
		if err := child.Write(ctx, message); err != nil {
			return nil, err
		}
	}
}

// Write sends the local server's message to the agent.
func (conn *Connection) Write(ctx context.Context, message jsonrpc.Message) error {
	conn.session.beforeSend(message)
	if err := conn.Connection.Write(ctx, message); err != nil {
		return err
	}
	conn.session.afterSend(message)
	return nil
}

// Close closes the agent's connection and the child's.
func (conn *Connection) Close() error {
	if child := conn.handedTo(); child != nil {
		_ = child.Close()
	}
	return conn.Connection.Close()
}

// Idle reports whether no request waits for an answer and the connection
// was not handed over yet.
func (conn *Connection) Idle() bool {
	return conn.session.idle() && conn.handedTo() == nil
}

// handedTo returns the child once the connection was handed over.
func (conn *Connection) handedTo() mcp.Connection {
	conn.mu.Lock()
	defer conn.mu.Unlock()
	return conn.child
}
