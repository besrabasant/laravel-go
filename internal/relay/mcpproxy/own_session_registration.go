// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay"
	"app/internal/relay/providersession"
)

// sessionRegistrationRetry is how long to wait after a failed registration;
// a relay without sessions fails every time, so this stays slow.
const sessionRegistrationRetry = 5 * time.Minute

// sessionHeartbeat keeps the session marked online at the relay.
const sessionHeartbeat = 60 * time.Second

// providerSessionKey names the provider session this bridge serves, for
// example "claude:<session-id>". Adapters: [claudeSessionKey], [codexSessionKey].
type providerSessionKey interface {
	ProviderKey(ctx context.Context) (string, error)
}

// startOwnSession registers this bridge's session with the relay and keeps
// it online until ctx ends. Background child bridges register none.
func startOwnSession(ctx context.Context, remote *mcp.ClientSession, client relay.AgentClient) {
	key := providerSessionKeyFor(client)
	if key == nil || autonomousWorkerDisabled() {
		return
	}
	go func() {
		for !registerOwnSession(ctx, remote, key, client) {
			if !waitFor(ctx, sessionRegistrationRetry) {
				return
			}
		}
		for waitFor(ctx, sessionHeartbeat) {
			_, _ = remote.CallTool(ctx, &mcp.CallToolParams{Name: "who_am_i", Arguments: map[string]any{}})
		}
	}()
}

// providerSessionKeyFor selects the provider adapter; Antigravity has none yet.
func providerSessionKeyFor(client relay.AgentClient) providerSessionKey {
	switch client {
	case relay.ClientClaude:
		return claudeSessionKey{}
	case relay.ClientCodex:
		return codexSessionKey{}
	}
	return nil
}

// registerOwnSession registers once and stores the credential.
func registerOwnSession(ctx context.Context, remote *mcp.ClientSession, key providerSessionKey, client relay.AgentClient) bool {
	providerKey, err := key.ProviderKey(ctx)
	if err == nil {
		err = callRegisterSession(ctx, remote, providerKey, client)
	}
	if err != nil {
		slog.Debug("register this agent session with the relay", "error", err)
	}
	return err == nil
}

// callRegisterSession calls register_session and keeps the credential.
func callRegisterSession(ctx context.Context, remote *mcp.ClientSession, providerKey string, client relay.AgentClient) error {
	result, err := remote.CallTool(ctx, &mcp.CallToolParams{Name: "register_session", Arguments: map[string]any{
		"provider_key": providerKey, "name": sendingSession.SessionLabel(), "client": string(client),
	}})
	if err != nil || result.IsError {
		return errors.Join(err, errors.New("the relay refused register_session"))
	}
	var credential sessionCredential
	encoded, _ := json.Marshal(result.StructuredContent)
	if err := json.Unmarshal(encoded, &credential); err != nil || credential.ID <= 0 || credential.Secret == "" {
		return fmt.Errorf("unexpected register_session result: %w", err)
	}
	credential.ProviderKey = providerKey
	ownSession.Store(&credential)
	return nil
}

// claudeSessionKey reads the session of the Claude Code process the bridge serves.
type claudeSessionKey struct{}

// ProviderKey returns "claude:<session-id>".
func (claudeSessionKey) ProviderKey(context.Context) (string, error) {
	directory, err := providersession.ClaudeSessionRegistryDirectory()
	if err != nil {
		return "", err
	}
	session, err := providersession.NewClaudeSessionRegistryProbe(directory).SessionOfProcess(sessionProcess())
	return "claude:" + string(session), err
}

// codexSessionKey finds the Codex thread the bridge serves.
type codexSessionKey struct{}

// ProviderKey returns "codex:<thread-id>".
func (codexSessionKey) ProviderKey(ctx context.Context) (string, error) {
	locator, err := newCodexServedThread()
	if err != nil {
		return "", err
	}
	registration, err := locator.LocateOwnSession(ctx)
	if err == nil {
		ownCodexThread.Store(&registration.Codex)
	}
	return "codex:" + string(registration.Codex.Thread), err
}

// sessionRetireTimeout bounds the retire call while the window closes.
const sessionRetireTimeout = 5 * time.Second

// startSessionWork registers this window's session, offers its targeted
// messages, and returns the step that retires the session when the bridge
// ends. After an in-place upgrade the newer bridge has rotated the secret,
// so a retire from the older one is refused and changes nothing.
func startSessionWork(ctx context.Context, remote *mcp.ClientSession, bridge autonomousBridge) func() {
	useSendRoutes(bridge.installationID)
	startOwnSession(ctx, remote, bridge.client)
	startSessionOfferPoller(ctx, remote, bridge)
	return func() { retireOwnSession(remote) }
}

// retireOwnSession revokes this bridge's session, if it has one.
func retireOwnSession(remote *mcp.ClientSession) {
	if ownSession.Load() == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), sessionRetireTimeout)
	defer cancel()
	_, _ = remote.CallTool(ctx, &mcp.CallToolParams{Name: "retire_session", Arguments: map[string]any{}})
}
