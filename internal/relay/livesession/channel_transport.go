// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay/replydelivery"
)

// errChannelNotReady is returned while no MCP client has connected and
// finished initializing; nothing is written then.
var errChannelNotReady = fmt.Errorf("%w: the MCP client has not initialized this bridge", replydelivery.ErrLiveSessionUnavailable)

// ChannelTransport wraps the bridge's stdio transport and keeps the
// connection it creates, so the bridge can send a notification method the
// MCP SDK has no public API for. The SDK's connection Write is safe for
// concurrent use with the server's own writes. It is the
// [NotificationWriter] adapter for [ClaudeChannelNotifier].
type ChannelTransport struct {
	base        mcp.Transport
	mu          sync.Mutex
	conn        mcp.Connection // Set by Connect; nil before.
	initialized atomic.Bool    // Set once the client sent notifications/initialized.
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
	watched := initializedWatch{Connection: conn, initialized: &transport.initialized}
	transport.mu.Lock()
	transport.conn = watched
	transport.mu.Unlock()
	return watched, nil
}

// Notify writes one JSON-RPC notification (no ID) on the recorded connection.
func (transport *ChannelTransport) Notify(ctx context.Context, method string, params any) error {
	transport.mu.Lock()
	conn := transport.conn
	transport.mu.Unlock()
	if conn == nil || !transport.initialized.Load() {
		return errChannelNotReady
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return fmt.Errorf("%w: encode %s: %w", replydelivery.ErrLiveOfferNotSent, method, err)
	}
	return conn.Write(ctx, &jsonrpc.Request{Method: method, Params: raw})
}
