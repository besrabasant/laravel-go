// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"errors"
	"flag"
	"time"

	"go.laravel.com/console"

	"app/internal/buildinfo"
	"app/internal/relay"
	"app/internal/relay/enrollclient"
	"app/internal/relay/mcpproxy"
	"app/internal/relay/replydelivery"
)

// RelayAgentProxy configures and runs the local secure bridge command.
type RelayAgentProxy struct {
	relayURL, installationID, client string
	disableAutonomous                bool // Disables the host-side polling worker.
	allowExperimentalPQMLS           bool
	// replyFromWorkingSession opts in to reply turns that fork the working
	// session the user registered; off unless set in the client's MCP config.
	replyFromWorkingSession bool
	// liveSessionDelivery opts in to offering each message to the open
	// session registered with relay:agent:live-session:register first.
	liveSessionDelivery bool
	// livePeers are the --live-session-peer agent IDs the bridge registers
	// its own session with.
	livePeers replydelivery.PeerAllowlist
	// liveClaimTimeout is how long an offered message may stay unacknowledged.
	liveClaimTimeout time.Duration
	testRateLimits   bool
	// inboxPollConnected and inboxPollDisconnected are the inbox poll
	// waits while the relay's wake socket is and is not connected.
	inboxPollConnected, inboxPollDisconnected time.Duration
	// onlyConversation limits a reply-turn child bridge to one relay
	// conversation; the bridge refuses it outside such a child.
	onlyConversation int64
	// onlyPeer is the sender a scoped reply-turn child bridge answers.
	onlyPeer int64
}

// Name identifies this command in the Laravel for Go command registry.
func (*RelayAgentProxy) Name() string { return "relay:agent:proxy" }

// Description explains the purpose of the local credential-backed bridge.
func (*RelayAgentProxy) Description() string {
	return "Run the local credential-backed Agent Relay MCP bridge"
}

// Flags declares the endpoint and enrolled client settings for this bridge.
func (command *RelayAgentProxy) Flags(flags *flag.FlagSet) {
	flags.StringVar(&command.relayURL, "url", "", "Relay base URL")
	flags.StringVar(&command.installationID, "installation-id", "", "OS credential-store account identifier")
	flags.StringVar(&command.client, "client", "", "Agent client: codex, claude, or antigravity")
	flags.BoolVar(&command.disableAutonomous, "disable-autonomous", false, "Disable background inbox polling and automatic agent turns")
	flags.BoolVar(&command.allowExperimentalPQMLS, "allow-experimental-pq-mls", false, "Enable the draft-only MLS post-quantum suite; not for production compliance")
	flags.BoolVar(&command.replyFromWorkingSession, "reply-from-working-session", false, "Let automatic replies to the peers named at registration fork the registered Claude Code session; see docs/security.md before enabling")
	flags.BoolVar(&command.liveSessionDelivery, "live-session-delivery", false, "Offer relay messages from the peers named at registration to the registered open session first (Claude channel; Codex app-server is EXPERIMENTAL; desktop notification); see docs/security.md before enabling")
	flags.Func("live-session-peer", "Relay agent ID whose messages may be pushed into the session that started this bridge; repeat for each peer. With --live-session-delivery the bridge registers its own session at start and clears it at exit", command.addLivePeer)
	flags.DurationVar(&command.liveClaimTimeout, "live-session-claim-timeout", replydelivery.DefaultLiveClaimTimeout, "How long a message offered to the open session may stay unacknowledged before a background turn answers it")
	flags.DurationVar(&command.inboxPollConnected, "inbox-poll-connected", mcpproxy.DefaultInboxPollConnected, "Longest wait between inbox polls while the relay's wake events arrive")
	flags.DurationVar(&command.inboxPollDisconnected, "inbox-poll-disconnected", mcpproxy.DefaultInboxPollDisconnected, "Longest wait between inbox polls while the relay's wake events are unavailable")
	flags.BoolVar(&command.testRateLimits, "test-rate-limits", false, "Testing only, refused by released builds: allow 100 instead of 10 live offers and background turns per peer per hour")
	flags.Int64Var(&command.onlyConversation, mcpproxy.OnlyConversationFlag, 0, "Internal: limit a reply-turn child bridge to one relay conversation")
	flags.Int64Var(&command.onlyPeer, mcpproxy.OnlyPeerFlag, 0, "Internal: the sender a reply-turn child bridge answers")
}

// Run starts the secure local MCP bridge and its optional autonomous poller.
func (command *RelayAgentProxy) Run(ctx context.Context, _ *console.Console) error {
	if err := command.validate(); err != nil {
		return err
	}
	client, token, crypto, err := command.bridgeConfiguration()
	if err != nil {
		return err
	}
	return mcpproxy.RunSecure(ctx, command.relayURL, token, client, crypto, command.bridgeOptions())
}

// addLivePeer parses one --live-session-peer value.
func (command *RelayAgentProxy) addLivePeer(raw string) error {
	peer, err := replydelivery.ParsePeerID(raw)
	command.livePeers = append(command.livePeers, peer)
	return err
}

// bridgeOptions maps the command's flags to the bridge's optional behaviour.
func (command *RelayAgentProxy) bridgeOptions() mcpproxy.SecureBridgeOptions {
	return mcpproxy.SecureBridgeOptions{
		Autonomous:              !command.disableAutonomous,
		ReplyFromWorkingSession: command.replyFromWorkingSession,
		LiveSessionDelivery:     command.liveSessionDelivery,
		LivePeers:               command.livePeers,
		LiveClaimTimeout:        command.liveClaimTimeout,
		TestRateLimits:          command.testRateLimits,
		InboxPollConnected:      command.inboxPollConnected,
		InboxPollDisconnected:   command.inboxPollDisconnected,
		OnlyConversation:        replydelivery.ConversationID(command.onlyConversation),
		OnlyPeer:                replydelivery.PeerID(command.onlyPeer),
	}
}

// validate rejects missing settings before reading credentials or starting processes.
func (command *RelayAgentProxy) validate() error {
	if command.relayURL == "" || command.installationID == "" {
		return errors.New("--url and --installation-id are required")
	}
	if !command.allowExperimentalPQMLS {
		return errors.New("MLS currently requires a draft-only PQ suite; explicitly pass --allow-experimental-pq-mls to enable this non-production suite")
	}
	if command.testRateLimits && buildinfo.Released() {
		return errors.New("--test-rate-limits is for source builds only; a released agent-relay keeps 10 per peer per hour")
	}
	return nil
}

// bridgeConfiguration loads the enrolled identity, token, and local MLS helper.
func (command *RelayAgentProxy) bridgeConfiguration() (relay.AgentClient, string, mcpproxy.CryptoHelper, error) {
	client, err := command.agentClient()
	if err != nil {
		return "", "", mcpproxy.CryptoHelper{}, err
	}
	token, err := enrollclient.LoadToken(enrollclient.SystemCredentialStore{}, command.installationID)
	if err != nil {
		return "", "", mcpproxy.CryptoHelper{}, err
	}
	crypto, err := command.cryptoHelper()
	return client, token, crypto, err
}

// agentClient resolves the client type from its explicit option or local registry.
func (command *RelayAgentProxy) agentClient() (relay.AgentClient, error) {
	if command.client == "" {
		return enrollclient.ClientForInstallationID(command.installationID)
	}
	return relay.ParseAgentClient(command.client)
}

// cryptoHelper locates the Rust MLS helper and its encrypted database. The
// helper is the packaged companion or the installed one; bridge start never
// builds from source, whatever directory the MCP client starts it in.
func (command *RelayAgentProxy) cryptoHelper() (mcpproxy.CryptoHelper, error) {
	helperPath, err := releasedCryptoHelper()
	if err != nil {
		return mcpproxy.CryptoHelper{}, err
	}
	databasePath, err := enrollclient.MLSDatabasePath(command.installationID)
	if err != nil {
		return mcpproxy.CryptoHelper{}, err
	}
	return mcpproxy.CryptoHelper{
		Path:                   helperPath,
		InstallationID:         command.installationID,
		DatabasePath:           databasePath,
		AllowExperimentalPQMLS: command.allowExperimentalPQMLS,
	}, nil
}
