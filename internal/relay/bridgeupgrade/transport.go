// SPDX-License-Identifier: MIT
// Version: 1.0.0

package bridgeupgrade

import (
	"context"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Transport wraps the agent's transport so its connection can be handed
// over later.
type Transport struct {
	base mcp.Transport
	mu   sync.Mutex
	conn *Connection
}

// NewTransport wraps base.
func NewTransport(base mcp.Transport) *Transport {
	return &Transport{base: base}
}

// Connect opens the base connection and keeps the wrapper.
func (transport *Transport) Connect(ctx context.Context) (mcp.Connection, error) {
	base, err := transport.base.Connect(ctx)
	if err != nil {
		return nil, err
	}
	conn := NewConnection(base)
	transport.mu.Lock()
	transport.conn = conn
	transport.mu.Unlock()
	return conn, nil
}

// Connection returns the open connection, or nil before Connect.
func (transport *Transport) Connection() *Connection {
	transport.mu.Lock()
	defer transport.mu.Unlock()
	return transport.conn
}
