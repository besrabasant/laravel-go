// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"log/slog"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay/bridgeupgrade"
)

// resumeConnectWindow is how long a bridge that replaced its image keeps
// trying to reach the relay. Its agent already counts on it, and gives up
// on the MCP server for good if the process exits.
const resumeConnectWindow = 2 * time.Minute

// resumeConnectRetry is the pause between those attempts.
const resumeConnectRetry = 5 * time.Second

// connectBridgeRemote takes the session an earlier image of this process
// saved, if any, into options and connects to the relay, retrying for a
// while when resuming.
func connectBridgeRemote(ctx context.Context, relayURL, token string, options SecureBridgeOptions) (*mcp.ClientSession, SecureBridgeOptions, error) {
	resume, err := bridgeupgrade.TakeResumeState()
	if err != nil {
		return nil, options, err
	}
	options.resume = resume
	if resume == nil {
		remote, err := ConnectRemote(ctx, relayURL, token)
		return remote, options, err
	}
	slog.Info("resuming the agent's MCP session on the newly installed agent-relay binary")
	remote, err := connectRemoteRetrying(ctx, relayURL, token, time.Now().Add(resumeConnectWindow))
	return remote, options, err
}

// connectRemoteRetrying connects to the relay until it succeeds, the
// deadline passes or ctx ends.
func connectRemoteRetrying(ctx context.Context, relayURL, token string, deadline time.Time) (*mcp.ClientSession, error) {
	for {
		remote, err := ConnectRemote(ctx, relayURL, token)
		if err == nil || time.Now().After(deadline) {
			return remote, err
		}
		slog.Warn("reach the relay after replacing the bridge's binary; retrying", "error", err)
		if !waitFor(ctx, resumeConnectRetry) {
			return nil, err
		}
	}
}
