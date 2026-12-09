// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Package bridgeupgrade moves a running MCP bridge onto a newly installed
// binary without the agent reconnecting: the old process starts the new
// binary as its child, replays the session's MCP handshake to it, and then
// forwards every message between the agent and the child.
package bridgeupgrade

import (
	"context"
	"errors"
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
	mu          sync.Mutex
	pending     pendingRequests
	initialize  *jsonrpc.Request
	initialized *jsonrpc.Request
	child       mcp.Connection
}

// NewConnection wraps base.
func NewConnection(base mcp.Connection) *Connection {
	return &Connection{Connection: base, pending: pendingRequests{}}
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
			conn.observe(message)
			return message, nil
		}
		if err := child.Write(ctx, message); err != nil {
			return nil, err
		}
	}
}

// Write sends the local server's message to the agent.
func (conn *Connection) Write(ctx context.Context, message jsonrpc.Message) error {
	if response, ok := message.(*jsonrpc.Response); ok {
		conn.mu.Lock()
		conn.pending.answered(response)
		conn.mu.Unlock()
	}
	return conn.Connection.Write(ctx, message)
}

// Close closes the agent's connection and the child's.
func (conn *Connection) Close() error {
	if child := conn.handedTo(); child != nil {
		_ = child.Close()
	}
	return conn.Connection.Close()
}

// Idle reports whether the handshake is done, no request waits for an
// answer, and the connection was not handed over yet.
func (conn *Connection) Idle() bool {
	conn.mu.Lock()
	defer conn.mu.Unlock()
	return conn.initialize != nil && len(conn.pending) == 0 && conn.child == nil
}

// observe records the handshake and counts requests that need an answer.
func (conn *Connection) observe(message jsonrpc.Message) {
	request, ok := message.(*jsonrpc.Request)
	if !ok {
		return
	}
	conn.mu.Lock()
	defer conn.mu.Unlock()
	switch {
	case request.Method == "initialize":
		conn.initialize = request
	case request.Method == "notifications/initialized":
		conn.initialized = request
	}
	conn.pending.observe(request)
}

// handedTo returns the child once the connection was handed over.
func (conn *Connection) handedTo() mcp.Connection {
	conn.mu.Lock()
	defer conn.mu.Unlock()
	return conn.child
}

// errNoHandshake refuses a handover before the agent initialized.
var errNoHandshake = errors.New("the agent has not initialized the MCP session yet")
