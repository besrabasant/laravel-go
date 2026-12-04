package mcpproxy

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"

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

func RunSecure(ctx context.Context, relayURL, token string, client relay.AgentClient, crypto CryptoHelper) error {
	remote, err := ConnectRemote(ctx, relayURL, token)
	if err != nil {
		return err
	}
	defer remote.Close()
	if !client.Valid() {
		return fmt.Errorf("unsupported secure bridge client %q", client)
	}
	agentName, err := authenticatedAgentName(ctx, remote)
	if err != nil {
		return fmt.Errorf("identify authenticated relay agent: %w", err)
	}
	crypto.AgentIdentity = string(client) + ":" + agentName

	server, err := NewSecureForwardingServer(ctx, remote, crypto)
	if err != nil {
		return err
	}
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

func newForwardingServer(ctx context.Context, remote *mcp.ClientSession, crypto MLSClient) (*mcp.Server, error) {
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
					return createSecureConversation(ctx, remote, crypto, request)
				case "send_message":
					return sendEncryptedMessage(ctx, remote, crypto, request)
				case "remove_member":
					return removeSecureMember(ctx, remote, crypto, request)
				case "read_inbox", "read_conversation":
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
