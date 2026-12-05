// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay"
)

type bearerTransport struct {
	base  http.RoundTripper
	token string
}

func (transport bearerTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	clone := request.Clone(request.Context())
	clone.Header = request.Header.Clone()
	if clone.Header == nil {
		clone.Header = make(http.Header)
	}
	clone.Header.Set("Authorization", "Bearer "+transport.token)
	return transport.base.RoundTrip(clone)
}

// Run exposes the relay's remote MCP tools over the local client's stdio transport.
func Run(ctx context.Context, relayURL, token string) error {
	remote, err := ConnectRemote(ctx, relayURL, token)
	if err != nil {
		return err
	}
	defer remote.Close()

	server, err := NewForwardingServer(ctx, remote)
	if err != nil {
		return err
	}
	if err := server.Run(ctx, &mcp.StdioTransport{}); err != nil {
		return fmt.Errorf("run local MCP bridge: %w", err)
	}
	return nil
}

// RunSecure runs an authenticated MLS bridge and its optional inbox poller.
func RunSecure(ctx context.Context, relayURL, token string, client relay.AgentClient, crypto CryptoHelper, autonomous bool) error {
	remote, err := ConnectRemote(ctx, relayURL, token)
	if err != nil {
		return err
	}
	defer remote.Close()
	return runSecureBridge(ctx, remote, relayURL, client, crypto, autonomous)
}

// runSecureBridge prepares and serves one authenticated local bridge session.
func runSecureBridge(ctx context.Context, remote *mcp.ClientSession, relayURL string, client relay.AgentClient, crypto CryptoHelper, autonomous bool) error {
	crypto, err := prepareSecureIdentity(ctx, remote, client, crypto)
	if err != nil {
		return err
	}
	server, err := NewSecureForwardingServer(ctx, remote, crypto)
	if err != nil {
		return err
	}
	stopKeyPackageRefresh := startKeyPackageRefresh(ctx, remote, crypto)
	defer stopKeyPackageRefresh()
	bridge := autonomousBridge{client: client, relayURL: relayURL, installationID: crypto.InstallationID}
	if err := startOptionalAutonomousInbox(ctx, server, bridge, autonomous); err != nil {
		return err
	}
	return serveSecureBridge(ctx, server)
}

// prepareSecureIdentity validates the relay client and binds its MLS identity.
func prepareSecureIdentity(ctx context.Context, remote *mcp.ClientSession, client relay.AgentClient, crypto CryptoHelper) (CryptoHelper, error) {
	if !client.Valid() {
		return CryptoHelper{}, fmt.Errorf("unsupported secure bridge client %q", client)
	}
	agentName, err := authenticatedAgentName(ctx, remote)
	if err != nil {
		return CryptoHelper{}, fmt.Errorf("identify authenticated relay agent: %w", err)
	}
	crypto.AgentIdentity = string(client) + ":" + agentName
	return crypto, nil
}

// startKeyPackageRefresh publishes the first package and returns its schedule cancel function.
func startKeyPackageRefresh(ctx context.Context, remote *mcp.ClientSession, crypto CryptoHelper) context.CancelFunc {
	refreshContext, cancel := context.WithTimeout(ctx, keyPackageRefreshTimeout)
	err := refreshKeyPackage(refreshContext, remote, crypto)
	cancel()
	if err != nil {
		slog.Warn("publish initial relay MLS KeyPackage", "error", err)
	}
	refreshScheduleContext, stopRefreshSchedule := context.WithCancel(ctx)
	go refreshKeyPackagesWhileConnected(refreshScheduleContext, remote, crypto, err != nil)
	return stopRefreshSchedule
}

// startOptionalAutonomousInbox starts polling only for normal enrolled bridge processes.
func startOptionalAutonomousInbox(ctx context.Context, server *mcp.Server, bridge autonomousBridge, enabled bool) error {
	if !enabled {
		return nil
	}
	if err := startAutonomousInbox(ctx, server, bridge); err != nil {
		return fmt.Errorf("start autonomous relay inbox: %w", err)
	}
	return nil
}

// serveSecureBridge exposes local encrypted tools over the provider's stdio connection.
func serveSecureBridge(ctx context.Context, server *mcp.Server) error {
	if err := server.Run(ctx, &mcp.StdioTransport{}); err != nil {
		return fmt.Errorf("run secure local MCP bridge: %w", err)
	}
	return nil
}

func ConnectRemote(ctx context.Context, relayURL, token string) (*mcp.ClientSession, error) {
	endpoint, err := mcpEndpoint(relayURL)
	if err != nil {
		return nil, err
	}
	if token == "" {
		return nil, fmt.Errorf("relay credential is empty")
	}

	remoteClient := mcp.NewClient(&mcp.Implementation{Name: "agent-relay-local-bridge", Version: "1.0.0"}, nil)
	remoteTransport := &mcp.StreamableClientTransport{
		Endpoint: endpoint,
		HTTPClient: &http.Client{Transport: bearerTransport{
			base:  http.DefaultTransport,
			token: token,
		}},
	}
	remote, err := remoteClient.Connect(ctx, remoteTransport, nil)
	if err != nil {
		return nil, fmt.Errorf("connect local bridge to relay: %w", err)
	}
	return remote, nil
}

func PublishKeyPackage(ctx context.Context, relayURL, token, keyPackage string) error {
	return callKeyPackageTool(ctx, relayURL, token, "publish_key_package", keyPackage)
}

func ReplaceKeyPackage(ctx context.Context, relayURL, token, keyPackage string) error {
	return callKeyPackageTool(ctx, relayURL, token, "replace_key_package", keyPackage)
}

func callKeyPackageTool(ctx context.Context, relayURL, token, toolName, keyPackage string) error {
	remote, err := ConnectRemote(ctx, relayURL, token)
	if err != nil {
		return err
	}
	defer remote.Close()

	result, err := remote.CallTool(ctx, &mcp.CallToolParams{
		Name:      toolName,
		Arguments: map[string]string{"key_package": keyPackage},
	})
	if err != nil {
		return fmt.Errorf("%s MLS KeyPackage: %w", toolName, err)
	}
	if result.IsError {
		return fmt.Errorf("relay rejected the MLS KeyPackage replacement")
	}
	return nil
}

func NewForwardingServer(ctx context.Context, remote *mcp.ClientSession) (*mcp.Server, error) {
	return newForwardingServer(ctx, remote, nil)
}

func NewSecureForwardingServer(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient) (*mcp.Server, error) {
	if crypto == nil {
		return nil, fmt.Errorf("secure relay bridge requires an MLS client")
	}
	return newForwardingServer(ctx, remote, crypto)
}

type secureRemoveMemberInput struct {
	ConversationID int64 `json:"conversation_id" jsonschema:"Conversation to update"`
	AgentID        int64 `json:"agent_id" jsonschema:"Member to remove"`
}

type peerFingerprintInput struct {
	ConversationID int64 `json:"conversation_id" jsonschema:"Conversation ID from a paused secure conversation setup"`
	AgentID        int64 `json:"agent_id" jsonschema:"Peer agent to inspect"`
}

type pinPeerIdentityInput struct {
	AgentID     int64  `json:"agent_id" jsonschema:"Peer agent ID"`
	Fingerprint string `json:"fingerprint" jsonschema:"SHA-256 fingerprint that was verified out of band"`
}

type getPinnedPeerIdentityInput struct {
	AgentID int64 `json:"agent_id" jsonschema:"Peer agent ID whose locally trusted signing key is requested"`
}

type rotatePeerIdentityInput struct {
	AgentID        int64  `json:"agent_id" jsonschema:"Peer agent ID whose signing key changed"`
	OldFingerprint string `json:"old_fingerprint" jsonschema:"Currently pinned SHA-256 fingerprint"`
	NewFingerprint string `json:"new_fingerprint" jsonschema:"New SHA-256 fingerprint compared with the peer over a trusted independent channel"`
}

type emptyToolInput struct{}

type recoverMissedCommitInput struct {
	ConversationID int64 `json:"conversation_id" jsonschema:"Conversation containing the already-delivered MLS Commit"`
	MessageID      int64 `json:"message_id" jsonschema:"Relay message ID of the Commit to recover"`
}

func newForwardingServer(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient) (*mcp.Server, error) {
	var applicationSendMu sync.Mutex
	remoteInfo := remote.InitializeResult()
	version := "unknown"
	if remoteInfo.ServerInfo != nil && remoteInfo.ServerInfo.Version != "" {
		version = remoteInfo.ServerInfo.Version
	}
	server := mcp.NewServer(&mcp.Implementation{
		Name:        "agent-relay",
		Title:       "Agent Relay",
		Description: "Durable conversations between coding agents",
		Version:     version,
	}, &mcp.ServerOptions{Instructions: remoteInfo.Instructions})

	sendMessageRegistered := false
	for tool, err := range remote.Tools(ctx, &mcp.ListToolsParams{}) {
		if err != nil {
			return nil, fmt.Errorf("list relay MCP tools: %w", err)
		}
		if crypto != nil {
			switch tool.Name {
			case "send_encrypted_message", "publish_key_package", "replace_key_package", "consume_key_package":
				continue
			case "remove_member":
				continue
			}
		}
		toolCopy := *tool
		if crypto != nil {
			switch toolCopy.Name {
			case "send_message":
				sendMessageRegistered = true
				toolCopy.Description = "Encrypt the message on this agent host with MLS before sending it to the relay"
			case "create_conversation":
				toolCopy.Description = "Create a relay conversation and automatically establish an MLS group with each member"
			case "remove_member":
				toolCopy.Description = "Create an authenticated MLS removal Commit locally and durably remove the member from the relay conversation"
			case "read_inbox", "read_conversation":
				toolCopy.Description = "Read relay messages and decrypt MLS envelopes locally; legacy plaintext messages are refused"
			}
		}
		server.AddTool(&toolCopy, func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			if crypto != nil {
				switch request.Params.Name {
				case "create_conversation":
					applicationSendMu.Lock()
					defer applicationSendMu.Unlock()
					return createSecureConversation(ctx, remote, crypto, request)
				case "send_message":
					applicationSendMu.Lock()
					defer applicationSendMu.Unlock()
					return sendEncryptedMessage(ctx, remote, crypto, request)
				case "remove_member":
					applicationSendMu.Lock()
					defer applicationSendMu.Unlock()
					return removeSecureMember(ctx, remote, crypto, request)
				case "read_inbox", "read_conversation":
					if request.Params.Name == "read_inbox" {
						applicationSendMu.Lock()
						defer applicationSendMu.Unlock()
					}
					return readDecryptedMessages(ctx, remote, crypto, request)
				case "acknowledge_message":
					return acknowledgeDecryptedMessage(ctx, remote, crypto, request)
				}
			}
			return remote.CallTool(ctx, &mcp.CallToolParams{
				Name:           request.Params.Name,
				Arguments:      request.Params.Arguments,
				Meta:           request.Params.Meta,
				InputResponses: request.Params.InputResponses,
				RequestState:   request.Params.RequestState,
			})
		})
	}
	if crypto != nil && !sendMessageRegistered {
		mcp.AddTool[encryptedSendInput, any](server, &mcp.Tool{
			Name:        "send_message",
			Description: "Encrypt the message on this agent host with MLS before sending it to the relay",
			Annotations: &mcp.ToolAnnotations{IdempotentHint: true},
		}, func(ctx context.Context, request *mcp.CallToolRequest, _ encryptedSendInput) (*mcp.CallToolResult, any, error) {
			applicationSendMu.Lock()
			defer applicationSendMu.Unlock()
			result, err := sendEncryptedMessage(ctx, remote, crypto, request)
			return result, nil, err
		})
	}
	if crypto != nil {
		mcp.AddTool[secureRemoveMemberInput, any](server, &mcp.Tool{
			Name: "remove_member", Description: "Create an MLS removal Commit locally and remove a conversation member",
			Annotations: &mcp.ToolAnnotations{IdempotentHint: true},
		}, func(ctx context.Context, request *mcp.CallToolRequest, _ secureRemoveMemberInput) (*mcp.CallToolResult, any, error) {
			result, err := removeSecureMember(ctx, remote, crypto, request)
			return result, nil, err
		})
		mcp.AddTool[peerFingerprintInput, any](server, &mcp.Tool{
			Name: "get_peer_fingerprint", Description: "Verify a peer KeyPackage locally and show its SHA-256 signing-key fingerprint for out-of-band comparison",
			Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		}, func(ctx context.Context, request *mcp.CallToolRequest, _ peerFingerprintInput) (*mcp.CallToolResult, any, error) {
			result, err := getPeerFingerprint(ctx, remote, crypto, request)
			return result, nil, err
		})
		mcp.AddTool[pinPeerIdentityInput, any](server, &mcp.Tool{
			Name: "pin_peer_identity", Description: "Pin a peer signing-key fingerprint only after a human has compared it out of band; pins cannot be silently replaced",
		}, func(ctx context.Context, _ *mcp.CallToolRequest, input pinPeerIdentityInput) (*mcp.CallToolResult, any, error) {
			if input.AgentID <= 0 {
				return nil, nil, fmt.Errorf("agent_id must be positive")
			}
			names, err := relayAgentNames(ctx, remote)
			if err != nil {
				return nil, nil, err
			}
			name, exists := names[input.AgentID]
			if !exists {
				return nil, nil, fmt.Errorf("peer is missing from the authenticated relay directory")
			}
			if err := crypto.PinPeer(ctx, input.AgentID, name, input.Fingerprint); err != nil {
				return nil, nil, err
			}
			return nil, map[string]bool{"pinned": true}, nil
		})
		mcp.AddTool[getPinnedPeerIdentityInput, any](server, &mcp.Tool{
			Name: "get_pinned_peer_identity", Description: "Read this installation's current pinned signing-key fingerprint and retained rollover fingerprints for a peer; compare new fingerprints out of band before rotating the pin",
			Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		}, func(ctx context.Context, _ *mcp.CallToolRequest, input getPinnedPeerIdentityInput) (*mcp.CallToolResult, any, error) {
			pin, err := getPinnedPeerIdentity(ctx, remote, crypto, input.AgentID)
			if err != nil {
				return nil, nil, err
			}
			return nil, pin, nil
		})
		mcp.AddTool[rotatePeerIdentityInput, any](server, &mcp.Tool{
			Name: "rotate_peer_identity_pin", Description: "After verifying the peer's new fingerprint over a trusted independent channel, move its current pin to trusted history and pin the new key; the old key remains trusted for existing MLS groups until their member updates are applied",
		}, func(ctx context.Context, _ *mcp.CallToolRequest, input rotatePeerIdentityInput) (*mcp.CallToolResult, any, error) {
			if input.AgentID <= 0 {
				return nil, nil, fmt.Errorf("agent_id must be positive")
			}
			names, err := relayAgentNames(ctx, remote)
			if err != nil {
				return nil, nil, err
			}
			name, exists := names[input.AgentID]
			if !exists {
				return nil, nil, fmt.Errorf("peer is missing from the authenticated relay directory")
			}
			if err := crypto.RotatePeerPin(ctx, input.AgentID, name, input.OldFingerprint, input.NewFingerprint); err != nil {
				return nil, nil, err
			}
			return nil, map[string]bool{"rotated": true}, nil
		})
		mcp.AddTool[emptyToolInput, any](server, &mcp.Tool{
			Name: "rotate_my_identity", Description: "Rotate this installation's MLS signing identity, update all locally indexed groups, publish a replacement KeyPackage, and durably deliver the group update Commits. Peers must verify the new fingerprint out of band.",
		}, func(ctx context.Context, request *mcp.CallToolRequest, _ emptyToolInput) (*mcp.CallToolResult, any, error) {
			applicationSendMu.Lock()
			defer applicationSendMu.Unlock()
			result, err := rotateMyIdentity(ctx, remote, crypto)
			return result, nil, err
		})
		mcp.AddTool[recoverMissedCommitInput, any](server, &mcp.Tool{
			Name: "recover_missed_commit", Description: "Recover a missed MLS Commit from encrypted conversation history after an epoch error; apply it locally and acknowledge only after MLS validation succeeds",
		}, func(ctx context.Context, _ *mcp.CallToolRequest, input recoverMissedCommitInput) (*mcp.CallToolResult, any, error) {
			applicationSendMu.Lock()
			defer applicationSendMu.Unlock()
			result, err := recoverMissedCommit(ctx, remote, crypto, input)
			return result, nil, err
		})
		mcp.AddTool[emptyToolInput, any](server, &mcp.Tool{
			Name: "my_identity_fingerprint", Description: "Show this agent installation's MLS signing-key fingerprint so a peer can verify it out of band",
			Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		}, func(ctx context.Context, _ *mcp.CallToolRequest, _ emptyToolInput) (*mcp.CallToolResult, any, error) {
			fingerprint, err := crypto.SelfFingerprint(ctx)
			if err != nil {
				return nil, nil, err
			}
			return nil, map[string]string{"fingerprint": fingerprint}, nil
		})
	}

	return server, nil
}

func mcpEndpoint(relayURL string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(relayURL))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", fmt.Errorf("relay URL must be an absolute HTTP(S) URL")
	}
	if parsed.Scheme == "http" {
		host := parsed.Hostname()
		ip := net.ParseIP(host)
		if host != "localhost" && (ip == nil || !ip.IsLoopback()) {
			return "", fmt.Errorf("unencrypted relay connections are allowed only to localhost")
		}
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/") + "/mcp"
	return parsed.String(), nil
}
