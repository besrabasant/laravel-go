// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"app/internal/relay"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type fakeMLSClient struct{}

type sentMessageCacheMLSClient struct {
	fakeMLSClient
	conversationID int64
	messageID      int64
	ciphertext     []byte
	plaintext      []byte
}

func (client *sentMessageCacheMLSClient) CacheSentMessage(_ context.Context, conversationID, messageID int64, ciphertext, plaintext []byte) error {
	client.conversationID = conversationID
	client.messageID = messageID
	client.ciphertext = append([]byte(nil), ciphertext...)
	client.plaintext = append([]byte(nil), plaintext...)
	return nil
}

func (client *sentMessageCacheMLSClient) EncryptApplicationMessage(_ context.Context, conversationID int64, _ string, plaintext []byte) (EncryptedApplicationMessage, error) {
	client.conversationID = conversationID
	client.plaintext = append([]byte(nil), plaintext...)
	client.ciphertext = append([]byte("encrypted:"), plaintext...)
	return EncryptedApplicationMessage{Ciphertext: append([]byte(nil), client.ciphertext...)}, nil
}

func (client *sentMessageCacheMLSClient) CompleteApplicationMessage(_ context.Context, _ string, messageID int64) error {
	client.messageID = messageID
	return nil
}

type pinRotationMLSClient struct {
	fakeMLSClient
	agentID        int64
	agentName      string
	oldFingerprint string
	newFingerprint string
}

type identityRotationMLSClient struct {
	fakeMLSClient
	events    *[]string
	outbox    []LifecycleDelivery
	appOutbox []ApplicationMessageDelivery
}

type pinnedPeerMLSClient struct {
	fakeMLSClient
	pin PinnedPeerIdentity
}

type missedCommitRecoveryMLSClient struct {
	fakeMLSClient
	processedMessageIDs []int64
}

func (client *missedCommitRecoveryMLSClient) ProcessCommit(_ context.Context, _, messageID int64, _ []byte) error {
	client.processedMessageIDs = append(client.processedMessageIDs, messageID)
	return nil
}

func (client pinnedPeerMLSClient) PinnedPeerIdentity(context.Context, int64) (PinnedPeerIdentity, error) {
	return client.pin, nil
}

func (client identityRotationMLSClient) CreateKeyPackage(context.Context) ([]byte, error) {
	*client.events = append(*client.events, "create-key-package")
	return []byte("replacement-key-package"), nil
}

func (client *identityRotationMLSClient) RotateIdentity(context.Context) (IdentityRotation, error) {
	*client.events = append(*client.events, "rotate")
	client.outbox = []LifecycleDelivery{{ID: 1, ConversationID: 9, TargetAgentID: 4, Kind: "commit", Payload: []byte("mls-commit")}}
	return IdentityRotation{RotationID: strings.Repeat("a", 48), Fingerprint: strings.Repeat("b", 64), UpdatedGroups: 2}, nil
}

func (client *identityRotationMLSClient) PendingLifecycleMessages(context.Context) ([]LifecycleDelivery, error) {
	*client.events = append(*client.events, "pending")
	return append([]LifecycleDelivery(nil), client.outbox...), nil
}

func (client *identityRotationMLSClient) PendingApplicationMessages(context.Context) ([]ApplicationMessageDelivery, error) {
	*client.events = append(*client.events, "pending-application")
	return append([]ApplicationMessageDelivery(nil), client.appOutbox...), nil
}

func (client *identityRotationMLSClient) CompleteApplicationMessage(_ context.Context, key string, _ int64) error {
	*client.events = append(*client.events, "complete-application")
	for index, message := range client.appOutbox {
		if message.IdempotencyKey == key {
			client.appOutbox = append(client.appOutbox[:index], client.appOutbox[index+1:]...)
			break
		}
	}
	return nil
}

func (client *identityRotationMLSClient) AcknowledgeLifecycleMessage(_ context.Context, id int64) error {
	*client.events = append(*client.events, "ack")
	for index, delivery := range client.outbox {
		if delivery.ID == id {
			client.outbox = append(client.outbox[:index], client.outbox[index+1:]...)
		}
	}
	return nil
}

func (client *identityRotationMLSClient) CompleteIdentityRotation(context.Context, string) error {
	*client.events = append(*client.events, "complete")
	return nil
}

func TestRotateMyIdentityPublishesAndDeliversBeforeRetiringOldKey(t *testing.T) {
	events := []string{}
	backend := mcp.NewServer(&mcp.Implementation{Name: "test-relay", Version: "test"}, nil)
	mcp.AddTool[struct {
		KeyPackage string `json:"key_package"`
	}, map[string]bool](backend, &mcp.Tool{Name: "replace_key_package"}, func(_ context.Context, _ *mcp.CallToolRequest, input struct {
		KeyPackage string `json:"key_package"`
	}) (*mcp.CallToolResult, map[string]bool, error) {
		if input.KeyPackage == "" {
			t.Fatal("replacement KeyPackage was empty")
		}
		events = append(events, "publish-key-package")
		return nil, map[string]bool{"replaced": true}, nil
	})
	mcp.AddTool[struct {
		ConversationID int64  `json:"conversation_id"`
		IdempotencyKey string `json:"idempotency_key"`
		Ciphertext     string `json:"ciphertext"`
	}, map[string]any](backend, &mcp.Tool{Name: "send_encrypted_message"}, func(_ context.Context, _ *mcp.CallToolRequest, input struct {
		ConversationID int64  `json:"conversation_id"`
		IdempotencyKey string `json:"idempotency_key"`
		Ciphertext     string `json:"ciphertext"`
	}) (*mcp.CallToolResult, map[string]any, error) {
		if strings.HasPrefix(input.IdempotencyKey, "lifecycle-") {
			events = append(events, "send-commit")
		} else {
			events = append(events, "send-application")
		}
		return nil, map[string]any{"id": int64(20)}, nil
	})
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return backend }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	remote, err := ConnectRemote(context.Background(), httpServer.URL, "test-token")
	if err != nil {
		t.Fatal(err)
	}
	defer remote.Close()
	crypto := &identityRotationMLSClient{
		events: &events,
		appOutbox: []ApplicationMessageDelivery{{
			ConversationID: 9,
			IdempotencyKey: "pending-application-message",
			Ciphertext:     []byte("application-message-from-current-epoch"),
		}},
	}
	result, err := rotateMyIdentity(context.Background(), remote, crypto)
	if err != nil {
		t.Fatalf("rotate identity: %v", err)
	}
	if result == nil || !strings.Contains(result.Content[0].(*mcp.TextContent).Text, strings.Repeat("b", 64)) {
		t.Fatalf("rotation result did not report new fingerprint: %#v", result)
	}
	want := []string{"pending-application", "send-application", "complete-application", "pending", "rotate", "create-key-package", "publish-key-package", "pending", "send-commit", "ack", "complete"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("rotation event order = %v, want %v", events, want)
	}
	if len(crypto.appOutbox) != 0 {
		t.Fatalf("pending application outbox remains after successful delivery: %+v", crypto.appOutbox)
	}
}

func TestRotateMyIdentityDoesNotAdvanceMLSStateWhenEarlierApplicationDeliveryFails(t *testing.T) {
	events := []string{}
	backend := mcp.NewServer(&mcp.Implementation{Name: "test-relay", Version: "test"}, nil)
	mcp.AddTool[struct {
		ConversationID int64  `json:"conversation_id"`
		IdempotencyKey string `json:"idempotency_key"`
		Ciphertext     string `json:"ciphertext"`
	}, any](backend, &mcp.Tool{Name: "send_encrypted_message"}, func(context.Context, *mcp.CallToolRequest, struct {
		ConversationID int64  `json:"conversation_id"`
		IdempotencyKey string `json:"idempotency_key"`
		Ciphertext     string `json:"ciphertext"`
	}) (*mcp.CallToolResult, any, error) {
		return nil, nil, errors.New("relay unavailable")
	})
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return backend }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	remote, err := ConnectRemote(context.Background(), httpServer.URL, "test-token")
	if err != nil {
		t.Fatal(err)
	}
	defer remote.Close()
	crypto := &identityRotationMLSClient{
		events: &events,
		appOutbox: []ApplicationMessageDelivery{{
			ConversationID: 9,
			IdempotencyKey: "pending-application-message",
			Ciphertext:     []byte("application-message-from-current-epoch"),
		}},
	}
	if _, err := rotateMyIdentity(context.Background(), remote, crypto); err == nil || !strings.Contains(err.Error(), "deliver earlier encrypted messages") {
		t.Fatalf("rotation error = %v, want earlier message delivery failure", err)
	}
	if want := []string{"pending-application"}; !reflect.DeepEqual(events, want) {
		t.Fatalf("rotation events = %v, want %v", events, want)
	}
	if len(crypto.appOutbox) != 1 {
		t.Fatalf("failed application delivery was removed from the outbox: %+v", crypto.appOutbox)
	}
}

func TestGetPinnedPeerIdentityConfirmsRelayNameAndReturnsPinHistory(t *testing.T) {
	type emptyInput struct{}
	type agentsOutput struct {
		Agents []relay.Agent `json:"agents"`
	}
	backend := mcp.NewServer(&mcp.Implementation{Name: "test-relay", Version: "test"}, nil)
	mcp.AddTool[emptyInput, agentsOutput](backend, &mcp.Tool{Name: "list_agents"}, func(context.Context, *mcp.CallToolRequest, emptyInput) (*mcp.CallToolResult, agentsOutput, error) {
		return nil, agentsOutput{Agents: []relay.Agent{{ID: 1, Name: "Codex"}}}, nil
	})
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return backend }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	remote, err := ConnectRemote(context.Background(), httpServer.URL, "test-token")
	if err != nil {
		t.Fatal(err)
	}
	defer remote.Close()
	pin := PinnedPeerIdentity{AgentID: 1, AgentName: "Codex", CurrentFingerprint: strings.Repeat("a", 64), HistoricalFingerprints: []string{strings.Repeat("b", 64)}}
	got, err := getPinnedPeerIdentity(context.Background(), remote, pinnedPeerMLSClient{pin: pin}, 1)
	if err != nil {
		t.Fatalf("get pinned peer identity: %v", err)
	}
	if !reflect.DeepEqual(got, pin) {
		t.Fatalf("pinned peer identity = %+v, want %+v", got, pin)
	}
	_, err = getPinnedPeerIdentity(context.Background(), remote, pinnedPeerMLSClient{pin: PinnedPeerIdentity{AgentID: 1, AgentName: "Imposter", CurrentFingerprint: pin.CurrentFingerprint}}, 1)
	if err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("mismatched local peer name error = %v", err)
	}
}

func (client *pinRotationMLSClient) RotatePeerPin(_ context.Context, agentID int64, agentName, oldFingerprint, newFingerprint string) error {
	client.agentID = agentID
	client.agentName = agentName
	client.oldFingerprint = oldFingerprint
	client.newFingerprint = newFingerprint
	return nil
}

func TestLocalMLSFailureIncludesDiagnosticAndRedactsLocalPaths(t *testing.T) {
	helper := CryptoHelper{
		DatabasePath:   "/home/user/.local/share/agent-relay/mls/install.sqlite3",
		InstallationID: "install-private-id",
	}
	err := localMLSFailure(errors.New("exit status 1"), "database error at /home/user/.local/share/agent-relay/mls/install.sqlite3 for install-private-id", helper)
	message := err.Error()
	if !strings.Contains(message, "database error") {
		t.Fatalf("failure did not preserve helper diagnostic: %q", message)
	}
	if strings.Contains(message, helper.DatabasePath) || strings.Contains(message, helper.InstallationID) {
		t.Fatalf("failure exposed private MLS paths or installation ID: %q", message)
	}
}

func TestRemoteToolErrorPreservesSafeDiagnostic(t *testing.T) {
	err := remoteToolError(&mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "agent is not a member"}}}, "KeyPackage request failed")
	if err == nil || !strings.Contains(err.Error(), "agent is not a member") {
		t.Fatalf("remote tool diagnostic = %v, want the relay explanation", err)
	}
}

func TestContainsPendingRemovalMatchesConversationAndTarget(t *testing.T) {
	deliveries := []LifecycleDelivery{{
		Kind: "removal", ConversationID: 12, TargetAgentID: 34,
	}}
	if !containsPendingRemoval(deliveries, 12, 34) {
		t.Fatal("matching durable removal was not detected")
	}
	if containsPendingRemoval(deliveries, 12, 35) || containsPendingRemoval(deliveries, 13, 34) {
		t.Fatal("removal for another conversation or target was treated as a retry")
	}
}

func TestRemoveSecureMemberRetriesPendingCommitWithoutMutatingGroupAgain(t *testing.T) {
	type emptyInput struct{}
	type agentsOutput struct {
		Agents []relay.Agent `json:"agents"`
	}
	type removalInput struct {
		ConversationID int64  `json:"conversation_id"`
		AgentID        int64  `json:"agent_id"`
		IdempotencyKey string `json:"idempotency_key"`
		Ciphertext     string `json:"ciphertext"`
	}

	backend := mcp.NewServer(&mcp.Implementation{Name: "test-relay", Version: "test"}, nil)
	listAgentCalls := 0
	mcp.AddTool[emptyInput, agentsOutput](backend, &mcp.Tool{Name: "list_agents"}, func(context.Context, *mcp.CallToolRequest, emptyInput) (*mcp.CallToolResult, agentsOutput, error) {
		listAgentCalls++
		return nil, agentsOutput{}, nil
	})
	delivered := 0
	validRemovalInput := true
	mcp.AddTool[removalInput, map[string]bool](backend, &mcp.Tool{Name: "remove_member"}, func(_ context.Context, _ *mcp.CallToolRequest, input removalInput) (*mcp.CallToolResult, map[string]bool, error) {
		if input.ConversationID != 12 || input.AgentID != 34 || input.IdempotencyKey == "" || input.Ciphertext == "" {
			validRemovalInput = false
		}
		delivered++
		return nil, map[string]bool{"removed": true}, nil
	})
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return backend }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()

	remote, err := ConnectRemote(context.Background(), httpServer.URL, "test-token")
	if err != nil {
		t.Fatal(err)
	}
	defer remote.Close()
	crypto := &lifecycleMLSClient{outbox: []LifecycleDelivery{{
		ID: 7, ConversationID: 12, TargetAgentID: 34, Kind: "removal", Payload: []byte("committed-removal"),
	}}}
	arguments, err := json.Marshal(map[string]any{"conversation_id": int64(12), "agent_id": int64(34)})
	if err != nil {
		t.Fatal(err)
	}
	_, err = removeSecureMember(context.Background(), remote, crypto, &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{
		Name: "remove_member", Arguments: arguments,
	}})
	if err != nil {
		t.Fatalf("retry pending removal: %v", err)
	}
	if !validRemovalInput || delivered != 1 || len(crypto.outbox) != 0 || len(crypto.removed) != 0 || listAgentCalls != 0 {
		t.Fatalf("retry state: validInput=%t delivered=%d outbox=%d regenerated=%d agentLookups=%d", validRemovalInput, delivered, len(crypto.outbox), len(crypto.removed), listAgentCalls)
	}
}

type lifecycleMLSClient struct {
	joined  int
	commits int
	outbox  []LifecycleDelivery
	pending []PendingInvitation
	invited []PendingInvitation
	removed []PendingInvitation
}

type recoveryMLSClient struct {
	fakeMLSClient
	pending []PendingInvitation
	invited []PendingInvitation
}

func (client *recoveryMLSClient) PendingInvites(context.Context) ([]PendingInvitation, error) {
	return append([]PendingInvitation(nil), client.pending...), nil
}

func (client *recoveryMLSClient) Invite(_ context.Context, conversationID, targetAgentID int64, requestID, agentName string, _ []byte) error {
	client.invited = append(client.invited, PendingInvitation{RequestID: requestID, ConversationID: conversationID, TargetAgentID: targetAgentID, AgentName: agentName})
	return nil
}

func (fakeMLSClient) Encrypt(_ context.Context, _ int64, plaintext []byte) ([]byte, error) {
	return append([]byte("encrypted:"), plaintext...), nil
}

func (fakeMLSClient) CacheSentMessage(context.Context, int64, int64, []byte, []byte) error {
	return nil
}

func (fakeMLSClient) EncryptApplicationMessage(_ context.Context, conversationID int64, _ string, plaintext []byte) (EncryptedApplicationMessage, error) {
	return EncryptedApplicationMessage{Ciphertext: append([]byte("encrypted:"), plaintext...)}, nil
}
func (fakeMLSClient) PendingApplicationMessages(context.Context) ([]ApplicationMessageDelivery, error) {
	return nil, nil
}
func (fakeMLSClient) CompleteApplicationMessage(context.Context, string, int64) error { return nil }
func (fakeMLSClient) RejectApplicationMessage(context.Context, string, string) error  { return nil }

func (fakeMLSClient) CreateKeyPackage(context.Context) ([]byte, error) {
	return []byte("key-package"), nil
}
func (fakeMLSClient) RotateIdentity(context.Context) (IdentityRotation, error) {
	return IdentityRotation{RotationID: strings.Repeat("a", 48), Fingerprint: strings.Repeat("b", 64), UpdatedGroups: 1}, nil
}
func (fakeMLSClient) CompleteIdentityRotation(context.Context, string) error { return nil }

func (fakeMLSClient) Decrypt(_ context.Context, _, _ int64, ciphertext []byte) (DecryptedMessage, error) {
	return DecryptedMessage{Plaintext: []byte("decrypted:" + string(ciphertext))}, nil
}

func (fakeMLSClient) PrepareInvite(context.Context, int64, int64) (string, bool, error) {
	return strings.Repeat("a", 64), false, nil
}

func (fakeMLSClient) Invite(context.Context, int64, int64, string, string, []byte) error { return nil }
func (fakeMLSClient) RemoveMember(context.Context, int64, int64, string) error           { return nil }
func (fakeMLSClient) PeerFingerprint(context.Context, string, []byte) (string, error) {
	return strings.Repeat("a", 64), nil
}
func (fakeMLSClient) PinPeer(context.Context, int64, string, string) error { return nil }
func (fakeMLSClient) PinnedPeerIdentity(_ context.Context, agentID int64) (PinnedPeerIdentity, error) {
	return PinnedPeerIdentity{AgentID: agentID, AgentName: "Codex", CurrentFingerprint: strings.Repeat("a", 64)}, nil
}
func (fakeMLSClient) RotatePeerPin(context.Context, int64, string, string, string) error {
	return nil
}
func (fakeMLSClient) SelfFingerprint(context.Context) (string, error) {
	return strings.Repeat("a", 64), nil
}
func (fakeMLSClient) PreparePeerInspection(context.Context, int64, int64) (string, error) {
	return strings.Repeat("c", 64), nil
}
func (fakeMLSClient) CompletePeerInspection(context.Context, int64, int64) error { return nil }

func (fakeMLSClient) PendingInvites(context.Context) ([]PendingInvitation, error) { return nil, nil }

func (fakeMLSClient) JoinWelcome(context.Context, int64, int64, []byte) error { return nil }

func (fakeMLSClient) ProcessCommit(context.Context, int64, int64, []byte) error { return nil }

func (fakeMLSClient) PendingLifecycleMessages(context.Context) ([]LifecycleDelivery, error) {
	return nil, nil
}

func (fakeMLSClient) AcknowledgeLifecycleMessage(context.Context, int64) error { return nil }
func (fakeMLSClient) AcknowledgeMessage(context.Context, int64) error          { return nil }

// GroupMembers reports a direct group of this test agent and Codex.
func (fakeMLSClient) GroupMembers(context.Context, int64) ([]string, error) {
	return []string{"claude:claude-test", "codex:Codex"}, nil
}

func (client *lifecycleMLSClient) Encrypt(_ context.Context, _ int64, plaintext []byte) ([]byte, error) {
	return append([]byte("encrypted:"), plaintext...), nil
}

func (*lifecycleMLSClient) CacheSentMessage(context.Context, int64, int64, []byte, []byte) error {
	return nil
}

func (*lifecycleMLSClient) EncryptApplicationMessage(_ context.Context, conversationID int64, _ string, plaintext []byte) (EncryptedApplicationMessage, error) {
	return EncryptedApplicationMessage{Ciphertext: append([]byte("encrypted:"), plaintext...)}, nil
}

func (*lifecycleMLSClient) PendingApplicationMessages(context.Context) ([]ApplicationMessageDelivery, error) {
	return nil, nil
}

func (*lifecycleMLSClient) RejectApplicationMessage(context.Context, string, string) error {
	return nil
}

func (*lifecycleMLSClient) CompleteApplicationMessage(context.Context, string, int64) error {
	return nil
}

func (client *lifecycleMLSClient) CreateKeyPackage(context.Context) ([]byte, error) {
	return []byte("key-package"), nil
}
func (client *lifecycleMLSClient) RotateIdentity(context.Context) (IdentityRotation, error) {
	return IdentityRotation{RotationID: strings.Repeat("a", 48), Fingerprint: strings.Repeat("b", 64), UpdatedGroups: 1}, nil
}
func (client *lifecycleMLSClient) CompleteIdentityRotation(context.Context, string) error { return nil }

func (client *lifecycleMLSClient) Decrypt(_ context.Context, _, _ int64, ciphertext []byte) (DecryptedMessage, error) {
	return DecryptedMessage{Plaintext: append([]byte("clear:"), ciphertext...)}, nil
}

func (client *lifecycleMLSClient) PrepareInvite(context.Context, int64, int64) (string, bool, error) {
	return strings.Repeat("b", 64), false, nil
}

func (client *lifecycleMLSClient) Invite(_ context.Context, conversationID, targetAgentID int64, requestID, agentName string, _ []byte) error {
	client.invited = append(client.invited, PendingInvitation{RequestID: requestID, ConversationID: conversationID, TargetAgentID: targetAgentID, AgentName: agentName})
	client.outbox = append(client.outbox, LifecycleDelivery{
		ID: int64(len(client.outbox) + 1), ConversationID: conversationID,
		TargetAgentID: targetAgentID, Kind: "welcome", Payload: []byte("welcome"),
	})
	return nil
}

func (client *lifecycleMLSClient) RemoveMember(_ context.Context, conversationID, targetAgentID int64, agentName string) error {
	client.removed = append(client.removed, PendingInvitation{ConversationID: conversationID, TargetAgentID: targetAgentID, AgentName: agentName})
	return nil
}
func (client *lifecycleMLSClient) PeerFingerprint(context.Context, string, []byte) (string, error) {
	return strings.Repeat("b", 64), nil
}
func (client *lifecycleMLSClient) PinPeer(context.Context, int64, string, string) error { return nil }
func (client *lifecycleMLSClient) PinnedPeerIdentity(_ context.Context, agentID int64) (PinnedPeerIdentity, error) {
	return PinnedPeerIdentity{AgentID: agentID, AgentName: "Codex", CurrentFingerprint: strings.Repeat("b", 64)}, nil
}
func (client *lifecycleMLSClient) RotatePeerPin(context.Context, int64, string, string, string) error {
	return nil
}
func (client *lifecycleMLSClient) SelfFingerprint(context.Context) (string, error) {
	return strings.Repeat("b", 64), nil
}
func (client *lifecycleMLSClient) PreparePeerInspection(context.Context, int64, int64) (string, error) {
	return strings.Repeat("d", 64), nil
}
func (client *lifecycleMLSClient) CompletePeerInspection(context.Context, int64, int64) error {
	return nil
}

func (client *lifecycleMLSClient) PendingInvites(context.Context) ([]PendingInvitation, error) {
	return append([]PendingInvitation(nil), client.pending...), nil
}

func (client *lifecycleMLSClient) PendingLifecycleMessages(context.Context) ([]LifecycleDelivery, error) {
	return append([]LifecycleDelivery(nil), client.outbox...), nil
}

func (client *lifecycleMLSClient) AcknowledgeLifecycleMessage(_ context.Context, id int64) error {
	for index, delivery := range client.outbox {
		if delivery.ID == id {
			client.outbox = append(client.outbox[:index], client.outbox[index+1:]...)
			return nil
		}
	}
	return nil
}

func (client *lifecycleMLSClient) JoinWelcome(_ context.Context, _, _ int64, welcome []byte) error {
	if string(welcome) != "welcome" {
		return errors.New("unexpected welcome")
	}
	client.joined++
	return nil
}

func (client *lifecycleMLSClient) ProcessCommit(_ context.Context, _, _ int64, commit []byte) error {
	if string(commit) != "commit" && string(commit) != "identity-commit" {
		return errors.New("unexpected commit")
	}
	client.commits++
	return nil
}

func (client *lifecycleMLSClient) AcknowledgeMessage(context.Context, int64) error { return nil }

// GroupMembers reports no roster, so transcripts name the other agent.
func (client *lifecycleMLSClient) GroupMembers(context.Context, int64) ([]string, error) {
	return nil, errors.New("no roster in this fake")
}

type echoInput struct {
	Value string `json:"value"`
}

type echoOutput struct {
	Value string `json:"value"`
}

func TestBridgeForwardsToolsAndKeepsBearerAuthOnUpstream(t *testing.T) {
	backend := mcp.NewServer(&mcp.Implementation{Name: "test-relay", Version: "test"}, nil)
	mcp.AddTool[echoInput, echoOutput](backend, &mcp.Tool{Name: "echo", Description: "Echo a value"}, func(_ context.Context, _ *mcp.CallToolRequest, input echoInput) (*mcp.CallToolResult, echoOutput, error) {
		return nil, echoOutput{Value: input.Value}, nil
	})
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return backend }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	httpServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer test-token" {
			http.Error(writer, "unauthorized", http.StatusUnauthorized)
			return
		}
		handler.ServeHTTP(writer, request)
	}))
	defer httpServer.Close()

	ctx := context.Background()
	remote, err := ConnectRemote(ctx, httpServer.URL, "test-token")
	if err != nil {
		t.Fatal(err)
	}
	defer remote.Close()
	forwarder, err := NewForwardingServer(ctx, remote)
	if err != nil {
		t.Fatal(err)
	}

	localClientTransport, localServerTransport := mcp.NewInMemoryTransports()
	localServerSession, err := forwarder.Connect(ctx, localServerTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer localServerSession.Close()
	localClient := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "test"}, nil)
	localClientSession, err := localClient.Connect(ctx, localClientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer localClientSession.Close()

	listed, err := localClientSession.ListTools(ctx, &mcp.ListToolsParams{})
	if err != nil {
		t.Fatal(err)
	}
	if len(listed.Tools) != 1 || listed.Tools[0].Name != "echo" {
		t.Fatalf("local tool list = %+v", listed.Tools)
	}
	result, err := localClientSession.CallTool(ctx, &mcp.CallToolParams{Name: "echo", Arguments: map[string]string{"value": "hello"}})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError || result.StructuredContent == nil {
		t.Fatalf("tool result = %+v", result)
	}
	structured, ok := result.StructuredContent.(map[string]any)
	if !ok || structured["value"] != "hello" {
		t.Fatalf("structured tool result = %#v", result.StructuredContent)
	}
}

func TestMcpEndpointRequiresHttpsOutsideLoopback(t *testing.T) {
	if _, err := mcpEndpoint("http://relay.example.test"); err == nil {
		t.Fatal("mcpEndpoint() unexpectedly accepted a remote plaintext URL")
	}
	if endpoint, err := mcpEndpoint("http://127.0.0.1:8000/"); err != nil || endpoint != "http://127.0.0.1:8000/mcp" {
		t.Fatalf("mcpEndpoint() = (%q, %v)", endpoint, err)
	}
}

func TestPublishKeyPackageUsesAuthenticatedRelayTool(t *testing.T) {
	type publishInput struct {
		KeyPackage string `json:"key_package"`
	}
	var (
		mu        sync.Mutex
		published string
	)
	backend := mcp.NewServer(&mcp.Implementation{Name: "test-relay", Version: "test"}, nil)
	mcp.AddTool[publishInput, map[string]bool](backend, &mcp.Tool{Name: "publish_key_package"}, func(_ context.Context, _ *mcp.CallToolRequest, input publishInput) (*mcp.CallToolResult, map[string]bool, error) {
		mu.Lock()
		published = input.KeyPackage
		mu.Unlock()
		return nil, map[string]bool{"published": true}, nil
	})
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return backend }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	httpServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer test-token" {
			http.Error(writer, "unauthorized", http.StatusUnauthorized)
			return
		}
		handler.ServeHTTP(writer, request)
	}))
	defer httpServer.Close()

	if err := PublishKeyPackage(context.Background(), httpServer.URL, "test-token", "c2lnbmVkLWtleS1wYWNrYWdl"); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if published != "c2lnbmVkLWtleS1wYWNrYWdl" {
		t.Fatalf("published package = %q", published)
	}
}

func TestReplaceKeyPackageUsesAuthenticatedRelayTool(t *testing.T) {
	type replaceInput struct {
		KeyPackage string `json:"key_package"`
	}
	var replaced string
	backend := mcp.NewServer(&mcp.Implementation{Name: "test-relay", Version: "test"}, nil)
	mcp.AddTool[replaceInput, map[string]bool](backend, &mcp.Tool{Name: "replace_key_package"}, func(_ context.Context, _ *mcp.CallToolRequest, input replaceInput) (*mcp.CallToolResult, map[string]bool, error) {
		replaced = input.KeyPackage
		return nil, map[string]bool{"replaced": true}, nil
	})
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return backend }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	httpServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer test-token" {
			http.Error(writer, "unauthorized", http.StatusUnauthorized)
			return
		}
		handler.ServeHTTP(writer, request)
	}))
	defer httpServer.Close()

	if err := ReplaceKeyPackage(context.Background(), httpServer.URL, "test-token", "cHFfa2V5X3BhY2thZ2U="); err != nil {
		t.Fatal(err)
	}
	if replaced != "cHFfa2V5X3BhY2thZ2U=" {
		t.Fatalf("replacement package = %q", replaced)
	}
}

func TestSecureForwardingServerEncryptsBeforeCallingRelay(t *testing.T) {
	useSessionLabel(t, "")
	type sendInput struct {
		ConversationID int64  `json:"conversation_id"`
		IdempotencyKey string `json:"idempotency_key"`
		Ciphertext     string `json:"ciphertext"`
		Body           string `json:"body"`
	}
	type encryptedSendInput struct {
		ConversationID int64  `json:"conversation_id"`
		IdempotencyKey string `json:"idempotency_key"`
		Ciphertext     string `json:"ciphertext"`
	}
	var received sendInput
	backend := mcp.NewServer(&mcp.Implementation{Name: "test-relay", Version: "test"}, nil)
	mcp.AddTool[encryptedSendInput, map[string]any](backend, &mcp.Tool{Name: "send_encrypted_message"}, func(_ context.Context, _ *mcp.CallToolRequest, input encryptedSendInput) (*mcp.CallToolResult, map[string]any, error) {
		received = sendInput{ConversationID: input.ConversationID, IdempotencyKey: input.IdempotencyKey, Ciphertext: input.Ciphertext}
		return nil, map[string]any{"id": int64(12), "sent": true}, nil
	})
	mcp.AddTool[sendInput, map[string]bool](backend, &mcp.Tool{Name: "send_message"}, func(_ context.Context, _ *mcp.CallToolRequest, input sendInput) (*mcp.CallToolResult, map[string]bool, error) {
		received = input
		return nil, map[string]bool{"sent": true}, nil
	})
	remoteTransport, remoteServerTransport := mcp.NewInMemoryTransports()
	remoteServer, err := backend.Connect(context.Background(), remoteServerTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer remoteServer.Close()
	remoteClient := mcp.NewClient(&mcp.Implementation{Name: "test-bridge", Version: "test"}, nil)
	remote, err := remoteClient.Connect(context.Background(), remoteTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer remote.Close()
	cache := &sentMessageCacheMLSClient{}
	bridge, err := NewSecureForwardingServer(context.Background(), remote, cache)
	if err != nil {
		t.Fatal(err)
	}
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	server, err := bridge.Connect(context.Background(), serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "test-agent", Version: "test"}, nil)
	session, err := client.Connect(context.Background(), clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	listed, err := session.ListTools(context.Background(), &mcp.ListToolsParams{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range listed.Tools {
		switch tool.Name {
		case "send_encrypted_message", "publish_key_package", "replace_key_package", "consume_key_package":
			t.Fatalf("secure bridge exposed a raw crypto tool: %s", tool.Name)
		}
	}
	hasRemoveTool := false
	hasPeerFingerprintTool := false
	hasPeerPinTool := false
	hasPeerRotationTool := false
	hasPinnedPeerIdentityTool := false
	hasRecoverMissedCommitTool := false
	hasSelfFingerprintTool := false
	for _, tool := range listed.Tools {
		if tool.Name == "remove_member" {
			hasRemoveTool = true
		}
		if tool.Name == "get_peer_fingerprint" {
			hasPeerFingerprintTool = true
		}
		if tool.Name == "pin_peer_identity" {
			hasPeerPinTool = true
		}
		if tool.Name == "rotate_peer_identity_pin" {
			hasPeerRotationTool = true
		}
		if tool.Name == "get_pinned_peer_identity" {
			hasPinnedPeerIdentityTool = true
		}
		if tool.Name == "recover_missed_commit" {
			hasRecoverMissedCommitTool = true
		}
		if tool.Name == "my_identity_fingerprint" {
			hasSelfFingerprintTool = true
		}
	}
	if !hasRemoveTool {
		t.Fatal("secure bridge did not expose the protected remove_member tool")
	}
	if !hasPeerFingerprintTool || !hasPeerPinTool || !hasPeerRotationTool || !hasPinnedPeerIdentityTool || !hasRecoverMissedCommitTool || !hasSelfFingerprintTool {
		t.Fatal("secure bridge did not expose peer identity verification tools")
	}
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "send_message", Arguments: map[string]any{
		"conversation_id": int64(9), "idempotency_key": "retry-key", "body": "secret body",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		var message string
		if len(result.Content) > 0 {
			if content, ok := result.Content[0].(*mcp.TextContent); ok {
				message = content.Text
			}
		}
		t.Fatalf("secure send failed: %s", message)
	}
	if received.Body != "" || received.ConversationID != 9 || received.IdempotencyKey != "retry-key" {
		t.Fatalf("relay received plaintext or lost message metadata: %+v", received)
	}
	if decoded, err := base64.StdEncoding.DecodeString(received.Ciphertext); err != nil || string(decoded) != "encrypted:secret body" {
		t.Fatalf("relay ciphertext = %q, decode error = %v", received.Ciphertext, err)
	}
	if cache.conversationID != 9 || cache.messageID != 12 || string(cache.ciphertext) != "encrypted:secret body" || string(cache.plaintext) != "secret body" {
		t.Fatalf("local sent-history cache = %+v", cache)
	}
}

func TestSecureConversationCreationPublishesMLSWelcomeAutomatically(t *testing.T) {
	type conversationInput struct {
		Kind     string  `json:"kind"`
		Name     string  `json:"name,omitempty"`
		AgentIDs []int64 `json:"agent_ids"`
	}
	type keyPackageInput struct {
		ConversationID int64  `json:"conversation_id"`
		AgentID        int64  `json:"agent_id"`
		RequestID      string `json:"request_id"`
	}
	type encryptedMessageInput struct {
		ConversationID int64  `json:"conversation_id"`
		IdempotencyKey string `json:"idempotency_key"`
		Ciphertext     string `json:"ciphertext"`
	}
	var sent encryptedMessageInput
	backend := mcp.NewServer(&mcp.Implementation{Name: "test-relay", Version: "test"}, nil)
	mcp.AddTool[conversationInput, map[string]int64](backend, &mcp.Tool{Name: "create_conversation"}, func(_ context.Context, _ *mcp.CallToolRequest, input conversationInput) (*mcp.CallToolResult, map[string]int64, error) {
		if len(input.AgentIDs) != 1 || input.AgentIDs[0] != 8 {
			return nil, nil, errors.New("unexpected conversation membership")
		}
		return nil, map[string]int64{"id": 9}, nil
	})
	type agentsOutput struct {
		Agents []relay.Agent `json:"agents"`
	}
	mcp.AddTool[struct{}, agentsOutput](backend, &mcp.Tool{Name: "list_agents"}, func(_ context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, agentsOutput, error) {
		return nil, agentsOutput{Agents: []relay.Agent{{ID: 8, Name: "Claude Code"}}}, nil
	})
	mcp.AddTool[keyPackageInput, map[string]string](backend, &mcp.Tool{Name: "consume_key_package"}, func(_ context.Context, _ *mcp.CallToolRequest, input keyPackageInput) (*mcp.CallToolResult, map[string]string, error) {
		if input.ConversationID != 9 || input.AgentID != 8 || input.RequestID != strings.Repeat("b", 64) {
			return nil, nil, errors.New("unexpected KeyPackage request")
		}
		return nil, map[string]string{"key_package": base64.StdEncoding.EncodeToString([]byte("signed-key-package"))}, nil
	})
	mcp.AddTool[encryptedMessageInput, map[string]bool](backend, &mcp.Tool{Name: "send_encrypted_message"}, func(_ context.Context, _ *mcp.CallToolRequest, input encryptedMessageInput) (*mcp.CallToolResult, map[string]bool, error) {
		sent = input
		return nil, map[string]bool{"sent": true}, nil
	})
	remoteTransport, remoteServerTransport := mcp.NewInMemoryTransports()
	remoteServer, err := backend.Connect(context.Background(), remoteServerTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer remoteServer.Close()
	remote, err := mcp.NewClient(&mcp.Implementation{Name: "bridge", Version: "test"}, nil).Connect(context.Background(), remoteTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer remote.Close()
	crypto := &lifecycleMLSClient{}
	bridge, err := NewSecureForwardingServer(context.Background(), remote, crypto)
	if err != nil {
		t.Fatal(err)
	}
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	server, err := bridge.Connect(context.Background(), serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "agent", Version: "test"}, nil).Connect(context.Background(), clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "create_conversation", Arguments: map[string]any{
		"kind": "direct", "agent_ids": []any{int64(8)},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("secure create conversation failed: %+v", result.Content)
	}
	if sent.ConversationID != 9 || sent.IdempotencyKey == "" {
		t.Fatalf("MLS Welcome was not sent with a stable idempotency key: %+v", sent)
	}
	if len(crypto.outbox) != 0 {
		t.Fatalf("successfully delivered lifecycle outbox was not acknowledged: %+v", crypto.outbox)
	}
	if len(crypto.invited) != 1 || crypto.invited[0].AgentName != "Claude Code" {
		t.Fatalf("invitation was not checked against the authenticated recipient identity: %+v", crypto.invited)
	}
	ciphertext, err := base64.StdEncoding.DecodeString(sent.Ciphertext)
	if err != nil {
		t.Fatal(err)
	}
	target, payload, ok := lifecycleTarget(ciphertext)
	if !ok || target != 8 || string(payload) != "welcome" || !bytes.HasPrefix(ciphertext, lifecycleWelcome.prefix()) {
		t.Fatalf("sent ciphertext is not a targeted MLS Welcome: %x", ciphertext)
	}
}

func TestPendingInvitationRecoveryReusesPersistedRequestID(t *testing.T) {
	const requestID = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	type consumeInput struct {
		ConversationID int64  `json:"conversation_id"`
		AgentID        int64  `json:"agent_id"`
		RequestID      string `json:"request_id"`
	}
	backend := mcp.NewServer(&mcp.Implementation{Name: "test-relay", Version: "test"}, nil)
	type agentsOutput struct {
		Agents []relay.Agent `json:"agents"`
	}
	mcp.AddTool[struct{}, agentsOutput](backend, &mcp.Tool{Name: "list_agents"}, func(_ context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, agentsOutput, error) {
		return nil, agentsOutput{Agents: []relay.Agent{{ID: 34, Name: "Claude Code"}}}, nil
	})
	mcp.AddTool[consumeInput, map[string]string](backend, &mcp.Tool{Name: "consume_key_package"}, func(_ context.Context, _ *mcp.CallToolRequest, input consumeInput) (*mcp.CallToolResult, map[string]string, error) {
		if input.ConversationID != 21 || input.AgentID != 34 || input.RequestID != requestID {
			return nil, nil, errors.New("recovery did not reuse the persisted request parameters")
		}
		return nil, map[string]string{"key_package": base64.StdEncoding.EncodeToString([]byte("reserved package"))}, nil
	})
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	server, err := backend.Connect(context.Background(), serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	remote, err := mcp.NewClient(&mcp.Implementation{Name: "bridge", Version: "test"}, nil).Connect(context.Background(), clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer remote.Close()

	crypto := &recoveryMLSClient{pending: []PendingInvitation{{RequestID: requestID, ConversationID: 21, TargetAgentID: 34}}}
	if err := recoverPendingInvitations(context.Background(), remote, crypto); err != nil {
		t.Fatalf("recover pending invitation: %v", err)
	}
	if len(crypto.invited) != 1 || crypto.invited[0].RequestID != requestID || crypto.invited[0].ConversationID != 21 || crypto.invited[0].TargetAgentID != 34 || crypto.invited[0].AgentName != "Claude Code" {
		t.Fatalf("completed invitation = %+v, want persisted request %s", crypto.invited, requestID)
	}
}

func TestSecureBridgeRefusesLegacyPlaintextInboxMessages(t *testing.T) {
	type inboxMessage struct {
		ConversationID  int64  `json:"conversation_id"`
		ProtocolVersion string `json:"protocol_version"`
		Body            string `json:"body,omitempty"`
	}
	backend := mcp.NewServer(&mcp.Implementation{Name: "test-relay", Version: "test"}, nil)
	mcp.AddTool[map[string]any, map[string]any](backend, &mcp.Tool{Name: "read_inbox"}, func(_ context.Context, _ *mcp.CallToolRequest, _ map[string]any) (*mcp.CallToolResult, map[string]any, error) {
		return nil, map[string]any{"messages": []inboxMessage{{ConversationID: 9, ProtocolVersion: "plaintext", Body: "legacy secret"}}}, nil
	})
	remoteTransport, remoteServerTransport := mcp.NewInMemoryTransports()
	remoteServer, err := backend.Connect(context.Background(), remoteServerTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer remoteServer.Close()
	remote, err := mcp.NewClient(&mcp.Implementation{Name: "bridge", Version: "test"}, nil).Connect(context.Background(), remoteTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer remote.Close()
	bridge, err := NewSecureForwardingServer(context.Background(), remote, fakeMLSClient{})
	if err != nil {
		t.Fatal(err)
	}
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	server, err := bridge.Connect(context.Background(), serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "agent", Version: "test"}, nil).Connect(context.Background(), clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "read_inbox", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError || len(result.Content) == 0 {
		t.Fatalf("secure bridge did not report the plaintext rejection: %+v", result)
	}
}

type replayErrorMLSClient struct{ fakeMLSClient }

func (replayErrorMLSClient) Decrypt(context.Context, int64, int64, []byte) (DecryptedMessage, error) {
	return DecryptedMessage{}, errors.New("MLS generation is too old")
}

func TestSecureBridgeKeepsHistoryReadableWhenLegacySentCiphertextCannotBeReplayed(t *testing.T) {
	backend := mcp.NewServer(&mcp.Implementation{Name: "test-relay", Version: "test"}, nil)
	senderID := int64(7)
	mcp.AddTool[map[string]any, map[string]any](backend, &mcp.Tool{Name: "read_conversation"}, func(_ context.Context, _ *mcp.CallToolRequest, _ map[string]any) (*mcp.CallToolResult, map[string]any, error) {
		return nil, map[string]any{"messages": []map[string]any{{
			"id": int64(18), "conversation_id": int64(4), "sender_id": senderID,
			"protocol_version": "mls-v1", "ciphertext": base64.StdEncoding.EncodeToString([]byte("ciphertext")),
		}}}, nil
	})
	mcp.AddTool[map[string]any, map[string]any](backend, &mcp.Tool{Name: "who_am_i"}, func(_ context.Context, _ *mcp.CallToolRequest, _ map[string]any) (*mcp.CallToolResult, map[string]any, error) {
		return nil, map[string]any{"id": int64(7), "name": "Codex"}, nil
	})
	remoteTransport, remoteServerTransport := mcp.NewInMemoryTransports()
	remoteServer, err := backend.Connect(context.Background(), remoteServerTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer remoteServer.Close()
	remote, err := mcp.NewClient(&mcp.Implementation{Name: "bridge", Version: "test"}, nil).Connect(context.Background(), remoteTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer remote.Close()
	bridge, err := NewSecureForwardingServer(context.Background(), remote, replayErrorMLSClient{})
	if err != nil {
		t.Fatal(err)
	}
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	server, err := bridge.Connect(context.Background(), serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "agent", Version: "test"}, nil).Connect(context.Background(), clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "read_conversation", Arguments: map[string]any{"conversation_id": int64(4)}})
	if err != nil || result.IsError {
		t.Fatalf("history call failed: result=%+v error=%v", result, err)
	}
	output, ok := result.StructuredContent.(map[string]any)
	if !ok {
		t.Fatalf("history result has unexpected type %T", result.StructuredContent)
	}
	messages := output["messages"].([]any)
	message := messages[0].(map[string]any)
	if message["history_status"] != "sent_message_unavailable_or_unverified_locally" || message["body"] != "" || message["ciphertext"] != nil {
		t.Fatalf("unreplayable sent history was not marked unavailable: %#v", message)
	}

	senderID = 6
	result, err = session.CallTool(context.Background(), &mcp.CallToolParams{Name: "read_conversation", Arguments: map[string]any{"conversation_id": int64(4)}})
	if err != nil || !result.IsError {
		t.Fatalf("unreplayable peer history should fail: result=%+v error=%v", result, err)
	}
	if !strings.Contains(result.Content[0].(*mcp.TextContent).Text, "message 18 in conversation 4") {
		t.Fatalf("history error omitted message context: %+v", result.Content)
	}
}

func TestSecureBridgeProcessesGroupCommitsAndWelcomesBeforeAcknowledging(t *testing.T) {
	var acknowledged []int64
	backend := mcp.NewServer(&mcp.Implementation{Name: "test-relay", Version: "test"}, nil)
	mcp.AddTool[map[string]any, map[string]any](backend, &mcp.Tool{Name: "read_inbox"}, func(_ context.Context, _ *mcp.CallToolRequest, _ map[string]any) (*mcp.CallToolResult, map[string]any, error) {
		messages := []map[string]any{
			{"id": int64(1), "conversation_id": int64(9), "protocol_version": "mls-v1", "ciphertext": base64.StdEncoding.EncodeToString(lifecycleEnvelope(lifecycleCommit, 8, []byte("commit")))},
			{"id": int64(2), "conversation_id": int64(9), "protocol_version": "mls-v1", "ciphertext": base64.StdEncoding.EncodeToString(lifecycleEnvelope(lifecycleWelcome, 8, []byte("welcome")))},
			{"id": int64(3), "conversation_id": int64(9), "protocol_version": "mls-v1", "ciphertext": base64.StdEncoding.EncodeToString(lifecycleEnvelope(lifecycleWelcome, 7, []byte("welcome")))},
			{"id": int64(4), "conversation_id": int64(9), "protocol_version": "mls-v1", "ciphertext": base64.StdEncoding.EncodeToString(lifecycleEnvelope(lifecycleIdentityCommit, 7, []byte("identity-commit")))},
			{"id": int64(5), "conversation_id": int64(9), "protocol_version": "mls-v1", "ciphertext": base64.StdEncoding.EncodeToString(lifecycleEnvelope(lifecycleIdentityCommit, 8, []byte("identity-commit")))},
		}
		return nil, map[string]any{"messages": messages}, nil
	})
	mcp.AddTool[map[string]any, map[string]any](backend, &mcp.Tool{Name: "who_am_i"}, func(_ context.Context, _ *mcp.CallToolRequest, _ map[string]any) (*mcp.CallToolResult, map[string]any, error) {
		return nil, map[string]any{"id": int64(7), "name": "Codex"}, nil
	})
	mcp.AddTool[map[string]any, map[string]any](backend, &mcp.Tool{Name: "acknowledge_message"}, func(_ context.Context, _ *mcp.CallToolRequest, input map[string]any) (*mcp.CallToolResult, map[string]any, error) {
		acknowledged = append(acknowledged, int64(input["message_id"].(float64)))
		return nil, map[string]any{"acknowledged": true}, nil
	})
	remoteTransport, remoteServerTransport := mcp.NewInMemoryTransports()
	remoteServer, err := backend.Connect(context.Background(), remoteServerTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer remoteServer.Close()
	remote, err := mcp.NewClient(&mcp.Implementation{Name: "bridge", Version: "test"}, nil).Connect(context.Background(), remoteTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer remote.Close()
	crypto := &lifecycleMLSClient{}
	bridge, err := NewSecureForwardingServer(context.Background(), remote, crypto)
	if err != nil {
		t.Fatal(err)
	}
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	server, err := bridge.Connect(context.Background(), serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "agent", Version: "test"}, nil).Connect(context.Background(), clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "read_inbox", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError || crypto.commits != 2 || crypto.joined != 1 {
		t.Fatalf("processed lifecycle result=%+v commits=%d welcomes=%d", result, crypto.commits, crypto.joined)
	}
	if len(acknowledged) != 5 || acknowledged[0] != 1 || acknowledged[1] != 2 || acknowledged[2] != 3 || acknowledged[3] != 4 || acknowledged[4] != 5 {
		t.Fatalf("acknowledged messages = %v", acknowledged)
	}
	output, ok := result.StructuredContent.(map[string]any)
	if !ok || len(output["messages"].([]any)) != 0 {
		t.Fatalf("lifecycle messages were exposed as conversation content: %#v", result.StructuredContent)
	}
}

func TestRecoverMissedCommitValidatesBeforeAcknowledging(t *testing.T) {
	var targetAgentID int64 = 4
	var acknowledged []int64
	backend := mcp.NewServer(&mcp.Implementation{Name: "test-relay", Version: "test"}, nil)
	mcp.AddTool[map[string]any, map[string]any](backend, &mcp.Tool{Name: "read_conversation"}, func(_ context.Context, _ *mcp.CallToolRequest, _ map[string]any) (*mcp.CallToolResult, map[string]any, error) {
		ciphertext := base64.StdEncoding.EncodeToString(lifecycleEnvelope(lifecycleCommit, targetAgentID, []byte("commit")))
		return nil, map[string]any{"messages": []map[string]any{{
			"id": int64(22), "conversation_id": int64(4), "sender_id": int64(1),
			"protocol_version": "mls-v1", "ciphertext": ciphertext,
		}}}, nil
	})
	mcp.AddTool[map[string]any, map[string]any](backend, &mcp.Tool{Name: "who_am_i"}, func(_ context.Context, _ *mcp.CallToolRequest, _ map[string]any) (*mcp.CallToolResult, map[string]any, error) {
		return nil, map[string]any{"id": int64(3), "name": "Antigravity"}, nil
	})
	mcp.AddTool[map[string]any, map[string]any](backend, &mcp.Tool{Name: "acknowledge_message"}, func(_ context.Context, _ *mcp.CallToolRequest, input map[string]any) (*mcp.CallToolResult, map[string]any, error) {
		messageID, ok := jsonInteger(input["message_id"])
		if !ok {
			return nil, nil, errors.New("invalid message ID")
		}
		acknowledged = append(acknowledged, messageID)
		return nil, map[string]any{"acknowledged": true}, nil
	})
	remoteTransport, serverTransport := mcp.NewInMemoryTransports()
	remoteServer, err := backend.Connect(context.Background(), serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer remoteServer.Close()
	remote, err := mcp.NewClient(&mcp.Implementation{Name: "bridge", Version: "test"}, nil).Connect(context.Background(), remoteTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer remote.Close()
	crypto := &missedCommitRecoveryMLSClient{}
	input := recoverMissedCommitInput{ConversationID: 4, MessageID: 22}
	if _, err := recoverMissedCommit(context.Background(), remote, crypto, input); err == nil {
		t.Fatal("recovered a Commit addressed to another agent")
	}
	if len(crypto.processedMessageIDs) != 0 || len(acknowledged) != 0 {
		t.Fatalf("wrong-target Commit changed state: processed=%v acknowledged=%v", crypto.processedMessageIDs, acknowledged)
	}
	targetAgentID = 3
	if _, err := recoverMissedCommit(context.Background(), remote, crypto, input); err != nil {
		t.Fatalf("recover targeted Commit: %v", err)
	}
	if !reflect.DeepEqual(crypto.processedMessageIDs, []int64{22}) || !reflect.DeepEqual(acknowledged, []int64{22}) {
		t.Fatalf("recovery state: processed=%v acknowledged=%v", crypto.processedMessageIDs, acknowledged)
	}
}

func TestPeerPinRotationUsesAuthenticatedAgentName(t *testing.T) {
	backend := mcp.NewServer(&mcp.Implementation{Name: "test-relay", Version: "test"}, nil)
	mcp.AddTool[map[string]any, map[string]any](backend, &mcp.Tool{Name: "list_agents"}, func(_ context.Context, _ *mcp.CallToolRequest, _ map[string]any) (*mcp.CallToolResult, map[string]any, error) {
		return nil, map[string]any{"agents": []map[string]any{{"id": int64(7), "name": "Claude Code"}}}, nil
	})
	remoteTransport, serverTransport := mcp.NewInMemoryTransports()
	remoteServer, err := backend.Connect(context.Background(), serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer remoteServer.Close()
	remote, err := mcp.NewClient(&mcp.Implementation{Name: "bridge", Version: "test"}, nil).Connect(context.Background(), remoteTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer remote.Close()
	crypto := &pinRotationMLSClient{}
	bridge, err := NewSecureForwardingServer(context.Background(), remote, crypto)
	if err != nil {
		t.Fatal(err)
	}
	clientTransport, bridgeTransport := mcp.NewInMemoryTransports()
	bridgeServer, err := bridge.Connect(context.Background(), bridgeTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer bridgeServer.Close()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "agent", Version: "test"}, nil).Connect(context.Background(), clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	oldFingerprint := strings.Repeat("a", 64)
	newFingerprint := strings.Repeat("b", 64)
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "rotate_peer_identity_pin", Arguments: map[string]any{
		"agent_id": int64(7), "old_fingerprint": oldFingerprint, "new_fingerprint": newFingerprint,
	}})
	if err != nil || result.IsError {
		t.Fatalf("rotate peer identity pin: result=%+v err=%v", result, err)
	}
	if crypto.agentID != 7 || crypto.agentName != "Claude Code" || crypto.oldFingerprint != oldFingerprint || crypto.newFingerprint != newFingerprint {
		t.Fatalf("rotation request = %+v, want trusted agent name and supplied fingerprints", crypto)
	}
}
