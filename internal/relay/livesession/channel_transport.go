// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// errChannelNotConnected is returned when no MCP client is connected yet.
var errChannelNotConnected = errors.New("the MCP client has not connected to this bridge")

// ChannelTransport wraps the bridge's stdio transport and keeps the
// connection it creates, so the bridge can send a notification method the
// MCP SDK has no public API for. The SDK's connection Write is safe for
// concurrent use with the server's own writes. It is the
// [NotificationWriter] adapter for [ClaudeChannelNotifier].
type ChannelTransport struct {
	base mcp.Transport
	mu   sync.Mutex
	conn mcp.Connection // Set by Connect; nil before.
}

// NewChannelTransport wraps base, usually &mcp.StdioTransport{}.
//
// Example:
//
//	transport := livesession.NewChannelTransport(&mcp.StdioTransport{})
//	notifier := livesession.NewClaudeChannelNotifier(transport)
//	err := server.Run(ctx, transport)
func NewChannelTransport(base mcp.Transport) *ChannelTransport {
	return &ChannelTransport{base: base}
}

// Connect opens the base connection and records it for [ChannelTransport.Notify].
func (transport *ChannelTransport) Connect(ctx context.Context) (mcp.Connection, error) {
	conn, err := transport.base.Connect(ctx)
	if err != nil {
		return nil, err
	}
	transport.mu.Lock()
	transport.conn = conn
	transport.mu.Unlock()
	return conn, nil
}

// Notify writes one JSON-RPC notification (no ID) on the recorded connection.
func (transport *ChannelTransport) Notify(ctx context.Context, method string, params any) error {
	transport.mu.Lock()
	conn := transport.conn
	transport.mu.Unlock()
	if conn == nil {
		return errChannelNotConnected
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return fmt.Errorf("encode %s: %w", method, err)
	}
	return conn.Write(ctx, &jsonrpc.Request{Method: method, Params: raw})
}
