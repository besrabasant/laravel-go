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

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay"
	"app/internal/relay/replydelivery"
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
	if credential := ownSession.Load(); credential != nil {
		clone.Header.Set(relaySessionHeader, credential.header())
	}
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

// RunSecure runs an authenticated MLS bridge with the selected optional
// behaviour, such as the inbox watcher.
func RunSecure(ctx context.Context, relayURL, token string, client relay.AgentClient, crypto CryptoHelper, options SecureBridgeOptions) error {
	if err := options.validate(); err != nil {
		return err
	}
	remote, err := ConnectRemote(ctx, relayURL, token)
	if err != nil {
		return err
	}
	defer remote.Close()
	return runSecureBridge(ctx, remote, relayURL, token, client, crypto, options)
}

// runSecureBridge prepares and serves one authenticated local bridge session.
func runSecureBridge(ctx context.Context, remote *mcp.ClientSession, relayURL, token string, client relay.AgentClient, crypto CryptoHelper, options SecureBridgeOptions) error {
	crypto, err := prepareSecureIdentity(ctx, remote, client, crypto)
	if err != nil {
		return err
	}
	stdio := newBridgeTransport(client, options)
	server, err := newSecureForwardingServer(ctx, remote, crypto, stdio.serverOptions)
	if err != nil {
		return err
	}
	membership := newLocalDirectConversation(crypto, crypto.AgentIdentity)
	restrictToConversation(server, newConversationScope(options, newRelayInboxLookup(remote), membership))
	surfaceSessionNotes(server, crypto.InstallationID)
	return runPreparedSecureBridge(ctx, remote, relayURL, token, client, crypto, options, preparedBridge{server: server, stdio: stdio})
}

// preparedBridge is the bridge's MCP server and the transport it is served on.
type preparedBridge struct {
	server *mcp.Server
	stdio  bridgeTransport
}

// runPreparedSecureBridge owns background delivery workers for the active bridge lifecycle.
func runPreparedSecureBridge(ctx context.Context, remote *mcp.ClientSession, relayURL, token string, client relay.AgentClient, crypto CryptoHelper, options SecureBridgeOptions, prepared preparedBridge) error {
	return runSecureBridgeLifetime(ctx, func(bridgeContext context.Context) error {
		return servePreparedSecureBridge(bridgeContext, remote, relayURL, token, client, crypto, options, prepared)
	})
}

// servePreparedSecureBridge runs key maintenance, inbox polling, and the
// live-session listener until MCP stdio closes.
// Its workers run on their own context, so an in-place upgrade can stop
// them while the connection keeps being served.
func servePreparedSecureBridge(ctx context.Context, remote *mcp.ClientSession, relayURL, token string, client relay.AgentClient, crypto CryptoHelper, options SecureBridgeOptions, prepared preparedBridge) error {
	workers, stopWorkers := context.WithCancel(ctx)
	defer stopWorkers()
	stopKeyPackageRefresh := startKeyPackageRefresh(workers, remote, crypto)
	defer stopKeyPackageRefresh()
	useSendRoutes(crypto.InstallationID)
	startOwnSession(workers, remote, client)
	startSessionOfferPoller(workers, remote, client, crypto.InstallationID, crypto)
	bridge := newWatcherBridge(relayURL, token, client, crypto, options)
	if err := startOptionalAutonomousInbox(workers, prepared.server, bridge, options.Autonomous); err != nil {
		return err
	}
	prepared.stdio.startLiveListener(workers, crypto.InstallationID)
	stopSelfRegistration := startLiveSelfRegistration(workers, client, crypto.InstallationID, options)
	defer stopSelfRegistration()
	upgrade := newBridgeUpgrade(&prepared.stdio)
	go upgrade.watch(ctx, func() { stopWorkers(); stopSelfRegistration() })
	return serveSecureBridge(ctx, prepared)
}

// newWatcherBridge describes this bridge to its inbox watcher. The
// working-session roster check reads this installation's own MLS state.
func newWatcherBridge(relayURL, token string, client relay.AgentClient, crypto CryptoHelper, options SecureBridgeOptions) autonomousBridge {
	return autonomousBridge{
		client: client, relayURL: relayURL, token: token, installationID: crypto.InstallationID,
		allowExperimentalPQMLS: crypto.AllowExperimentalPQMLS, replyFromWorkingSession: options.ReplyFromWorkingSession,
		membership:          newLocalDirectConversation(crypto, crypto.AgentIdentity),
		liveSessionDelivery: options.LiveSessionDelivery, liveClaimTimeout: options.LiveClaimTimeout, roster: crypto,
		rateLimits: options.rateLimits(),
	}
}

// rateLimits selects the delivery budgets: the test budgets only when
// --test-rate-limits was given, the defaults otherwise.
func (options SecureBridgeOptions) rateLimits() replydelivery.PeerRateLimits {
	if options.TestRateLimits {
		return replydelivery.TestPeerRateLimits()
	}
	return replydelivery.PeerRateLimits{}
}

// runSecureBridgeLifetime cancels every bridge-owned worker when the MCP session ends.
func runSecureBridgeLifetime(ctx context.Context, serve func(context.Context) error) error {
	bridgeContext, cancel := context.WithCancel(ctx)
	defer cancel()
	return serve(bridgeContext)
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
	if !enabled || autonomousWorkerDisabled() {
		return nil
	}
	keepAwakeOnTerminalStop(ctx)
	go superviseAutonomousInbox(ctx, server, bridge)
	return nil
}

// serveSecureBridge exposes local encrypted tools over the provider's stdio connection.
func serveSecureBridge(ctx context.Context, prepared preparedBridge) error {
	if err := prepared.server.Run(ctx, prepared.stdio.transport); err != nil {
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
	return connectRemoteEndpoint(ctx, endpoint, token)
}

// connectRemoteEndpoint opens the authenticated Streamable HTTP MCP transport.
func connectRemoteEndpoint(ctx context.Context, endpoint, token string) (*mcp.ClientSession, error) {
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

	return publishKeyPackageWithSession(ctx, remote, toolName, keyPackage)
}

// publishKeyPackageWithSession checks the relay response after authenticated publication.
func publishKeyPackageWithSession(ctx context.Context, remote *mcp.ClientSession, toolName, keyPackage string) error {
	result, err := remote.CallTool(ctx, &mcp.CallToolParams{Name: toolName, Arguments: map[string]string{"key_package": keyPackage}})
	if err != nil {
		return fmt.Errorf("%s MLS KeyPackage: %w", toolName, err)
	}
	if result.IsError {
		return fmt.Errorf("relay rejected the MLS KeyPackage replacement")
	}
	return nil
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
