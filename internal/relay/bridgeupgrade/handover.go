// SPDX-License-Identifier: MIT
// Version: 1.0.0

package bridgeupgrade

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// HandOver replays the agent's handshake to child, discarding the child's
// answer (the agent already has one), and then forwards every message both
// ways. When the child's side ends, the agent's connection is closed so the
// local server, and with it this process, ends too.
func (conn *Connection) HandOver(ctx context.Context, child mcp.Connection) error {
	initialize, initialized := conn.handshake()
	if initialize == nil {
		return errNoHandshake
	}
	if err := replayHandshake(ctx, child, initialize, initialized); err != nil {
		return err
	}
	conn.mu.Lock()
	conn.child = child
	conn.mu.Unlock()
	go conn.pumpFromChild(ctx, child)
	return nil
}

// handshake returns the recorded handshake messages.
func (conn *Connection) handshake() (*jsonrpc.Request, *jsonrpc.Request) {
	conn.mu.Lock()
	defer conn.mu.Unlock()
	return conn.initialize, conn.initialized
}

// pumpFromChild copies the child's messages to the agent until it ends.
func (conn *Connection) pumpFromChild(ctx context.Context, child mcp.Connection) {
	defer conn.Connection.Close()
	for {
		message, err := child.Read(ctx)
		if err != nil || conn.Connection.Write(ctx, message) != nil {
			return
		}
	}
}

// replayHandshake sends initialize, waits for its answer, then sends the
// initialized notification when the agent sent one.
func replayHandshake(ctx context.Context, child mcp.Connection, initialize, initialized *jsonrpc.Request) error {
	if err := child.Write(ctx, initialize); err != nil {
		return fmt.Errorf("send the handshake to the new bridge: %w", err)
	}
	if err := awaitResponse(ctx, child, initialize.ID); err != nil {
		return err
	}
	if initialized == nil {
		return nil
	}
	return child.Write(ctx, initialized)
}

// awaitResponse reads until the answer to id arrives.
func awaitResponse(ctx context.Context, child mcp.Connection, id jsonrpc.ID) error {
	for {
		message, err := child.Read(ctx)
		if err != nil {
			return fmt.Errorf("read the new bridge's handshake answer: %w", err)
		}
		if response, ok := message.(*jsonrpc.Response); ok && response.ID == id {
			if response.Error != nil {
				return fmt.Errorf("the new bridge refused the handshake: %w", response.Error)
			}
			return nil
		}
	}
}
