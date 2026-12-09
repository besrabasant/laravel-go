// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"log/slog"
	"net"
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay"
	"app/internal/relay/bridgeupgrade"
	"app/internal/relay/livesession"
)

// bridgeTransport is how a bridge talks to its own MCP client. By default
// it is plain stdio with the SDK's default server options. A Claude bridge
// started with --live-session-delivery wraps stdio so it can write channel
// notifications, declares the channel capability, and accepts offers that
// the installation's watcher forwards to it.
type bridgeTransport struct {
	transport mcp.Transport
	// stdio is the agent's stdio connection under any wrapper, which an
	// in-place upgrade freezes.
	stdio *bridgeupgrade.StdioTransport
	// serverOptions adjusts the MCP server options; identity by default.
	serverOptions func(mcp.ServerOptions) mcp.ServerOptions
	// channel is set only for a live-delivery Claude bridge.
	channel *livesession.ChannelTransport
}

// newBridgeTransport selects the transport for this bridge's client and options.
// It resumes the session in options when an earlier image saved one.
func newBridgeTransport(client relay.AgentClient, options SecureBridgeOptions) bridgeTransport {
	stdio := bridgeupgrade.NewStdioTransport(options.resume)
	if !options.LiveSessionDelivery || client != relay.ClientClaude {
		return bridgeTransport{transport: stdio, stdio: stdio, serverOptions: plainServerOptions}
	}
	channel := livesession.NewChannelTransport(stdio)
	return bridgeTransport{transport: channel, stdio: stdio, serverOptions: livesession.WithClaudeChannel, channel: channel}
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
	listener, token, err := listenForLiveOffers(ctx, installationID)
	if err != nil {
		slog.Warn("start live-session listener", "error", err)
		return
	}
	go livesession.NewLiveSessionListener(livesession.NewClaudeChannelNotifier(bridge.channel), token).Serve(ctx, listener)
}

// listenForLiveOffers opens the owner-only socket named after this bridge's
// parent process and then writes its token.
func listenForLiveOffers(ctx context.Context, installationID string) (net.Listener, livesession.ForwardToken, error) {
	socketPath, err := prepareLiveSocketPath(installationID)
	if err != nil {
		return nil, "", err
	}
	listener, err := livesession.ListenOwnerOnly(socketPath)
	if err != nil {
		return nil, "", err
	}
	token, err := startTokenFile(ctx, socketPath)
	if err != nil {
		_ = listener.Close()
	}
	return listener, token, err
}

// prepareLiveSocketPath creates this bridge's socket directory and returns
// the socket path named after its parent process.
func prepareLiveSocketPath(installationID string) (string, error) {
	files, err := prepareAutonomousWatcherFiles(installationID)
	if err != nil {
		return "", err
	}
	if err := prepareLiveSocketDirectory(files.socketDirectory); err != nil {
		return "", err
	}
	return files.liveSocketPath(sessionProcess()), nil
}

// startTokenFile writes this start's token beside the socket it already
// listens on (so it never overwrites a running bridge's token) and removes
// it when ctx ends. Only processes that can read the user's owner-only
// watcher directory can then send offers.
func startTokenFile(ctx context.Context, socketPath string) (livesession.ForwardToken, error) {
	token, err := livesession.NewForwardToken()
	if err != nil {
		return "", err
	}
	path := livesession.ForwardTokenPath(socketPath)
	if err := livesession.WriteForwardToken(path, token); err != nil {
		return "", err
	}
	go func() {
		<-ctx.Done()
		_ = os.Remove(path)
	}()
	return token, nil
}
