// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"log/slog"
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay"
	"app/internal/relay/livesession"
)

// bridgeTransport is how a bridge talks to its own MCP client. By default
// it is plain stdio with the SDK's default server options. A Claude bridge
// started with --live-session-delivery wraps stdio so it can write channel
// notifications, declares the channel capability, and accepts offers that
// the installation's watcher forwards to it.
type bridgeTransport struct {
	transport mcp.Transport
	// serverOptions adjusts the MCP server options; identity by default.
	serverOptions func(mcp.ServerOptions) mcp.ServerOptions
	// channel is set only for a live-delivery Claude bridge.
	channel *livesession.ChannelTransport
}

// newBridgeTransport selects the transport for this bridge's client and options.
func newBridgeTransport(client relay.AgentClient, options SecureBridgeOptions) bridgeTransport {
	if !options.LiveSessionDelivery || client != relay.ClientClaude {
		return bridgeTransport{transport: &mcp.StdioTransport{}, serverOptions: plainServerOptions}
	}
	channel := livesession.NewChannelTransport(&mcp.StdioTransport{})
	return bridgeTransport{transport: channel, serverOptions: livesession.WithClaudeChannel, channel: channel}
}

// plainServerOptions leaves the server options unchanged.
func plainServerOptions(options mcp.ServerOptions) mcp.ServerOptions {
	return options
}

// startLiveListener serves forwarded offers on the socket named after this
// bridge's parent process, the Claude session it runs in, until ctx ends.
// Only that session's registration routes offers here. A listener that
// cannot start is logged: the bridge still serves its tools, and offers to
// this session are declined and fall back to background turns.
func (bridge bridgeTransport) startLiveListener(ctx context.Context, installationID string) {
	if bridge.channel == nil {
		return
	}
	files, err := prepareAutonomousWatcherFiles(installationID)
	if err != nil {
		slog.Warn("prepare live-session listener", "error", err)
		return
	}
	listener, err := livesession.ListenOwnerOnly(files.liveSocketPath(os.Getppid()))
	if err != nil {
		slog.Warn("start live-session listener", "error", err)
		return
	}
	go livesession.NewLiveSessionListener(livesession.NewClaudeChannelNotifier(bridge.channel)).Serve(ctx, listener)
}
