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
	key := sessionKeyOf(client)
	if key == nil || autonomousWorkerDisabled() {
		return
	}
	go func() {
		for !registerOwnSession(ctx, remote, key, client) {
			if !waitFor(ctx, sessionRegistrationRetry) {
				return
			}
		}
		keepSessionOnline(ctx, remote, relayActivity)
	}()
}

// keepSessionOnline calls who_am_i only when the bridge made no other
// relay call for a heartbeat interval; any call already marks the session
// seen, so a bridge whose pollers call the relay sends no heartbeat.
func keepSessionOnline(ctx context.Context, remote *mcp.ClientSession, activity *relayActivityClock) {
	for waitFor(ctx, activity.heartbeatWait(time.Now(), sessionHeartbeat)) {
		if activity.heartbeatDue(time.Now(), sessionHeartbeat) {
			_, _ = remote.CallTool(ctx, &mcp.CallToolParams{Name: "who_am_i", Arguments: map[string]any{}})
		}
	}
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
