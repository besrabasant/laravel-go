// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"encoding/base64"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// expiredInvitationRequestID stays stable so retries can prove request continuity.
const expiredInvitationRequestID = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// TestPendingInvitationRecoveryRetriesAfterPackageExpiry checks that a failed
// expired-package lookup leaves the durable invitation eligible for retry.
func TestPendingInvitationRecoveryRetriesAfterPackageExpiry(t *testing.T) {
	var attempts atomic.Int32
	backend := newExpiringInvitationRelay(&attempts)
	remote := connectInvitationRelay(t, backend)
	crypto := pendingRecoveryClient()
	assertInvitationWaitsForReplacement(t, remote, crypto)
	_ = remote.Close()
	restartedRemote := connectInvitationRelay(t, backend)
	assertInvitationResumesWithReplacement(t, restartedRemote, pendingRecoveryClient())
}

// pendingRecoveryClient models one SQLCipher invitation journal surviving a restart.
func pendingRecoveryClient() *recoveryMLSClient {
	return &recoveryMLSClient{pending: []PendingInvitation{{RequestID: expiredInvitationRequestID, ConversationID: 21, TargetAgentID: 34}}}
}

// assertInvitationWaitsForReplacement verifies expiry never completes or discards the invite.
func assertInvitationWaitsForReplacement(t *testing.T, remote *mcp.ClientSession, crypto *recoveryMLSClient) {
	t.Helper()
	if err := recoverPendingInvitations(context.Background(), remote, crypto); err == nil {
		t.Fatal("expired KeyPackage recovery succeeded before a replacement was published")
	}
	if len(crypto.invited) != 0 {
		t.Fatalf("expired invitation unexpectedly changed MLS state: %+v", crypto.invited)
	}
}

// assertInvitationResumesWithReplacement checks the same request ID completes after refresh.
func assertInvitationResumesWithReplacement(t *testing.T, remote *mcp.ClientSession, crypto *recoveryMLSClient) {
	t.Helper()
	if err := recoverPendingInvitations(context.Background(), remote, crypto); err != nil {
		t.Fatalf("resume invitation after replacement publication: %v", err)
	}
	if len(crypto.invited) != 1 || crypto.invited[0].RequestID != expiredInvitationRequestID {
		t.Fatalf("recovered invitations = %+v, want persisted request %s", crypto.invited, expiredInvitationRequestID)
	}
}

// newExpiringInvitationRelay returns a local MCP relay that publishes a package on retry.
func newExpiringInvitationRelay(attempts *atomic.Int32) *mcp.Server {
	backend := mcp.NewServer(&mcp.Implementation{Name: "test-relay", Version: "test"}, nil)
	relay := expiringInvitationRelay{attempts: attempts}
	mcp.AddTool[struct{}, map[string]any](backend, &mcp.Tool{Name: "list_agents"}, relay.listAgents)
	mcp.AddTool[invitationPackageRequest, map[string]string](backend, &mcp.Tool{Name: "consume_key_package"}, relay.consumePackage)
	return backend
}

// connectInvitationRelay establishes and registers cleanup for the in-memory MCP pair.
func connectInvitationRelay(t *testing.T, backend *mcp.Server) *mcp.ClientSession {
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	server, err := backend.Connect(context.Background(), serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	remote, err := mcp.NewClient(&mcp.Implementation{Name: "bridge", Version: "test"}, nil).Connect(context.Background(), clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = remote.Close(); _ = server.Close() })
	return remote
}

type invitationPackageRequest struct {
	// ConversationID binds the one-time package request to its pending group.
	ConversationID int64 `json:"conversation_id"`
	// AgentID identifies the intended recipient.
	AgentID int64 `json:"agent_id"`
	// RequestID is persisted before package consumption and must survive retries.
	RequestID string `json:"request_id"`
}

// expiringInvitationRelay simulates package expiry followed by client refresh.
type expiringInvitationRelay struct {
	// attempts selects the simulated expiry response before replacement delivery.
	attempts *atomic.Int32
}

// listAgents returns the authenticated recipient identity used during invite recovery.
func (relay expiringInvitationRelay) listAgents(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, map[string]any, error) {
	return nil, map[string]any{"agents": []map[string]any{{"id": 34, "name": "Claude Code"}}}, nil
}

// consumePackage rejects the expired package once, then returns its refreshed replacement.
func (relay expiringInvitationRelay) consumePackage(_ context.Context, _ *mcp.CallToolRequest, request invitationPackageRequest) (*mcp.CallToolResult, map[string]string, error) {
	if request.ConversationID != 21 || request.AgentID != 34 || request.RequestID != expiredInvitationRequestID {
		return nil, nil, errors.New("recovery changed its persisted invitation parameters")
	}
	if relay.attempts.Add(1) == 1 {
		return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: "KeyPackage expired"}}}, nil, nil
	}
	return nil, map[string]string{"key_package": base64.StdEncoding.EncodeToString([]byte("replacement package"))}, nil
}
