// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"context"
	"sync/atomic"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// initializedMethod is the client notification that completes the MCP
// handshake; channel notifications are only meaningful after it.
const initializedMethod = "notifications/initialized"

// initializedWatch is a decorator over the bridge's stdio connection that
// records when the MCP client finished initializing. Reads and writes pass
// through unchanged.
type initializedWatch struct {
	mcp.Connection
	initialized *atomic.Bool
}

// Read passes the message on and notes the initialized notification.
func (watch initializedWatch) Read(ctx context.Context) (jsonrpc.Message, error) {
	message, err := watch.Connection.Read(ctx)
	if request, ok := message.(*jsonrpc.Request); ok && err == nil && request.Method == initializedMethod {
		watch.initialized.Store(true)
	}
	return message, err
}
