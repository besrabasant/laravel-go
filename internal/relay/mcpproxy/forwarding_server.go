// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"fmt"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// secureRemoveMemberInput identifies the conversation member requested for removal.
type secureRemoveMemberInput struct {
	ConversationID int64 `json:"conversation_id" jsonschema:"Conversation to update"`
	AgentID        int64 `json:"agent_id" jsonschema:"Member to remove"`
}

// peerFingerprintInput identifies the peer KeyPackage to verify out of band.
type peerFingerprintInput struct {
	ConversationID int64 `json:"conversation_id" jsonschema:"Conversation ID from a paused secure conversation setup"`
	AgentID        int64 `json:"agent_id" jsonschema:"Peer agent to inspect"`
}

// pinPeerIdentityInput contains the owner-verified fingerprint to pin locally.
type pinPeerIdentityInput struct {
	AgentID     int64  `json:"agent_id" jsonschema:"Peer agent ID"`
	Fingerprint string `json:"fingerprint" jsonschema:"SHA-256 fingerprint that was verified out of band"`
}

// getPinnedPeerIdentityInput selects an existing local peer pin.
type getPinnedPeerIdentityInput struct {
	AgentID int64 `json:"agent_id" jsonschema:"Peer agent ID whose locally trusted signing key is requested"`
}

// rotatePeerIdentityInput authorizes a pin change from a verified current value.
type rotatePeerIdentityInput struct {
	AgentID        int64  `json:"agent_id" jsonschema:"Peer agent ID whose signing key changed"`
	OldFingerprint string `json:"old_fingerprint" jsonschema:"Currently pinned SHA-256 fingerprint"`
	NewFingerprint string `json:"new_fingerprint" jsonschema:"New SHA-256 fingerprint compared with the peer over a trusted independent channel"`
}

// emptyToolInput describes tools with no caller-provided arguments.
type emptyToolInput struct{}

// recoverMissedCommitInput identifies a previously delivered MLS Commit.
type recoverMissedCommitInput struct {
	ConversationID int64 `json:"conversation_id" jsonschema:"Conversation containing the already-delivered MLS Commit"`
	MessageID      int64 `json:"message_id" jsonschema:"Relay message ID of the Commit to recover"`
}

// NewForwardingServer exposes relay MCP tools without local MLS interception.
func NewForwardingServer(ctx context.Context, remote *mcp.ClientSession) (*mcp.Server, error) {
	return newForwardingServer(ctx, remote, nil, plainServerOptions)
}

// NewSecureForwardingServer exposes relay MCP tools with local MLS protection.
func NewSecureForwardingServer(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient) (*mcp.Server, error) {
	return newSecureForwardingServer(ctx, remote, crypto, plainServerOptions)
}

// newSecureForwardingServer is [NewSecureForwardingServer] with server
// options adjusted by serverOptions, for example to declare the Claude
// channel capability.
func newSecureForwardingServer(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, serverOptions func(mcp.ServerOptions) mcp.ServerOptions) (*mcp.Server, error) {
	if crypto == nil {
		return nil, fmt.Errorf("secure relay bridge requires an MLS client")
	}
	return newForwardingServer(ctx, remote, crypto, serverOptions)
}

// newForwardingServer builds a proxy server and registers the selected tool groups.
func newForwardingServer(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient, serverOptions func(mcp.ServerOptions) mcp.ServerOptions) (*mcp.Server, error) {
	server := newRelayMCPServer(remote, serverOptions)
	lock := &sync.Mutex{}
	registered, err := registerRemoteTools(ctx, server, remote, crypto, lock)
	if err != nil {
		return nil, err
	}
	if crypto != nil {
		registerSecureTools(server, remote, crypto, lock, registered)
	}
	return server, nil
}

// newRelayMCPServer retains the relay's advertised identity and instructions.
func newRelayMCPServer(remote *mcp.ClientSession, serverOptions func(mcp.ServerOptions) mcp.ServerOptions) *mcp.Server {
	info := remote.InitializeResult()
	version := relayServerVersion(info.ServerInfo)
	implementation := &mcp.Implementation{Name: "agent-relay", Title: "Agent Relay", Description: "Durable conversations between coding agents", Version: version}
	options := serverOptions(mcp.ServerOptions{Instructions: withPeerRoutingGuidance(info.Instructions)})
	return mcp.NewServer(implementation, &options)
}

// relayServerVersion returns a stable fallback when the relay omits its version.
func relayServerVersion(info *mcp.Implementation) string {
	if info == nil || info.Version == "" {
		return "unknown"
	}
	return info.Version
}
