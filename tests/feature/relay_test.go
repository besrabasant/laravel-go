// SPDX-License-Identifier: MIT
// Version: 1.0.0

package feature_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"

	"app/internal/relay"
	"app/services"
	"app/tests"
)

func TestAgentsExchangeMessagesWithAtLeastOnceAcknowledgements(t *testing.T) {
	client := tests.NewTestClient(t)
	service := services.From(client.Context()).Relay

	sender, senderToken, err := service.CreateAgent(client.Context(), "Codex")
	if err != nil {
		t.Fatal(err)
	}
	receiver, _, err := service.CreateAgent(client.Context(), "Claude Code")
	if err != nil {
		t.Fatal(err)
	}

	authenticated, err := service.Authenticate(client.Context(), senderToken.Secret)
	if err != nil || authenticated.ID != sender.ID {
		t.Fatalf("Authenticate() = (%d, %v), want agent %d", authenticated.ID, err, sender.ID)
	}

	conversation, err := service.CreateConversation(client.Context(), sender.ID, relay.DirectConversation, "", []int64{receiver.ID})
	if err != nil {
		t.Fatal(err)
	}
	conversations, err := service.Conversations(client.Context(), receiver.ID)
	if err != nil || len(conversations) != 1 || conversations[0].ID != conversation.ID {
		t.Fatalf("Conversations() = (%+v, %v), want conversation %d", conversations, err, conversation.ID)
	}

	body := base64.StdEncoding.EncodeToString([]byte("Please review the migration."))
	message, err := service.SendEncryptedMessage(client.Context(), sender.ID, conversation.ID, "turn-42-message-1", body)
	if err != nil {
		t.Fatal(err)
	}
	retried, err := service.SendEncryptedMessage(client.Context(), sender.ID, conversation.ID, "turn-42-message-1", body)
	if err != nil || retried.ID != message.ID {
		t.Fatalf("idempotent retry = (%d, %v), want message %d", retried.ID, err, message.ID)
	}

	inbox, err := service.Inbox(client.Context(), receiver.ID, 0)
	if err != nil || len(inbox) != 1 || inbox[0].ID != message.ID {
		t.Fatalf("Inbox() = (%+v, %v), want message %d", inbox, err, message.ID)
	}
	if err := service.Acknowledge(client.Context(), sender.ID, message.ID); !errors.Is(err, relay.ErrNotFound) {
		t.Fatalf("sender acknowledgement error = %v, want not found", err)
	}
	if err := service.Acknowledge(client.Context(), receiver.ID, message.ID); err != nil {
		t.Fatal(err)
	}
	if err := service.Acknowledge(client.Context(), receiver.ID, message.ID); err != nil {
		t.Fatalf("repeated acknowledgement: %v", err)
	}
	inbox, err = service.Inbox(client.Context(), receiver.ID, 0)
	if err != nil || len(inbox) != 0 {
		t.Fatalf("Inbox() after acknowledgement = (%+v, %v), want empty", inbox, err)
	}
	history, hasMore, err := service.ConversationHistory(client.Context(), receiver.ID, conversation.ID, 0, 50)
	if err != nil || hasMore || len(history) != 1 || history[0].ID != message.ID {
		t.Fatalf("ConversationHistory() = (%+v, %v, %v), want acknowledged message %d", history, hasMore, err, message.ID)
	}

	if err := service.RevokeToken(client.Context(), senderToken.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Authenticate(client.Context(), senderToken.Secret); !errors.Is(err, relay.ErrForbidden) {
		t.Fatalf("Authenticate() with revoked token error = %v, want forbidden", err)
	}
	rotated, err := service.IssueToken(client.Context(), sender.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Authenticate(client.Context(), rotated.Secret); err != nil {
		t.Fatalf("Authenticate() with replacement token: %v", err)
	}
}

func TestMembershipRemovalIsAtomicAndStopsFutureDelivery(t *testing.T) {
	client := tests.NewTestClient(t)
	service := services.From(client.Context()).Relay
	owner, _, err := service.CreateAgent(client.Context(), "Removal Owner")
	if err != nil {
		t.Fatal(err)
	}
	target, _, err := service.CreateAgent(client.Context(), "Removal Target")
	if err != nil {
		t.Fatal(err)
	}
	remaining, _, err := service.CreateAgent(client.Context(), "Remaining Member")
	if err != nil {
		t.Fatal(err)
	}
	conversation, err := service.CreateConversation(client.Context(), owner.ID, relay.RoomConversation, "removal test", []int64{target.ID, remaining.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.SendEncryptedMessage(client.Context(), owner.ID, conversation.ID, "before-removal", "AQID"); err != nil {
		t.Fatal(err)
	}
	removed, err := service.RemoveMember(client.Context(), owner.ID, conversation.ID, target.ID, "remove-target-1", "BAUG")
	if err != nil {
		t.Fatal(err)
	}
	retry, err := service.RemoveMember(client.Context(), owner.ID, conversation.ID, target.ID, "remove-target-1", "BAUG")
	if err != nil || retry.ID != removed.ID {
		t.Fatalf("removal retry = (%d, %v), want message %d", retry.ID, err, removed.ID)
	}
	if _, err := service.RemoveMember(client.Context(), owner.ID, conversation.ID, remaining.ID, "remove-target-1", "BAUG"); !errors.Is(err, relay.ErrConflict) {
		t.Fatalf("idempotency key reused for another target: %v", err)
	}
	if _, err := service.RemoveMember(client.Context(), remaining.ID, conversation.ID, target.ID, "unauthorized-removal", "BAUG"); !errors.Is(err, relay.ErrForbidden) {
		t.Fatalf("non-owner removal error = %v, want forbidden", err)
	}
	inbox, err := service.Inbox(client.Context(), target.ID, 20)
	if err != nil || len(inbox) != 0 {
		t.Fatalf("removed member inbox = (%+v, %v), want empty", inbox, err)
	}
	if _, err := service.SendEncryptedMessage(client.Context(), owner.ID, conversation.ID, "after-removal", "BwgJ"); err != nil {
		t.Fatal(err)
	}
	inbox, err = service.Inbox(client.Context(), remaining.ID, 20)
	if err != nil || len(inbox) != 3 || inbox[2].IdempotencyKey != "after-removal" {
		t.Fatalf("remaining member inbox = (%+v, %v), want prior, removal, and later messages", inbox, err)
	}
}

func TestEncryptedMessagesAreStoredAsOpaqueCiphertext(t *testing.T) {
	client := tests.NewTestClient(t)
	service := services.From(client.Context()).Relay
	sender, _, err := service.CreateAgent(client.Context(), "Codex")
	if err != nil {
		t.Fatal(err)
	}
	receiver, _, err := service.CreateAgent(client.Context(), "Claude Code")
	if err != nil {
		t.Fatal(err)
	}
	outsider, _, err := service.CreateAgent(client.Context(), "Antigravity")
	if err != nil {
		t.Fatal(err)
	}
	conversation, err := service.CreateConversation(client.Context(), sender.ID, relay.DirectConversation, "", []int64{receiver.ID})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := service.SendEncryptedMessage(client.Context(), sender.ID, conversation.ID, "encrypted-1", "not base64!"); !errors.Is(err, relay.ErrInvalid) {
		t.Fatalf("malformed encrypted payload error = %v, want invalid", err)
	}
	wire := []byte{0x00, 0x01, 0xfe, 0x7f, 0x80, 0x10}
	ciphertext := base64.StdEncoding.EncodeToString(wire)
	message, err := service.SendEncryptedMessage(client.Context(), sender.ID, conversation.ID, "encrypted-1", ciphertext)
	if err != nil {
		t.Fatal(err)
	}
	if message.ProtocolVersion != relay.MLSProtocolV1 || message.Body != "" || message.Ciphertext != ciphertext {
		t.Fatalf("stored encrypted message = %+v, want opaque MLS envelope", message)
	}
	retried, err := service.SendEncryptedMessage(client.Context(), sender.ID, conversation.ID, "encrypted-1", ciphertext)
	if err != nil || retried.ID != message.ID {
		t.Fatalf("idempotent encrypted retry = (%+v, %v), want message %d", retried, err, message.ID)
	}
	if _, err := service.SendEncryptedMessage(client.Context(), sender.ID, conversation.ID, "encrypted-1", base64.StdEncoding.EncodeToString([]byte("different"))); !errors.Is(err, relay.ErrConflict) {
		t.Fatalf("reused idempotency key with different ciphertext = %v, want conflict", err)
	}
	if _, err := service.SendEncryptedMessage(client.Context(), outsider.ID, conversation.ID, "encrypted-2", ciphertext); !errors.Is(err, relay.ErrForbidden) {
		t.Fatalf("non-member encrypted send error = %v, want forbidden", err)
	}

	inbox, err := service.Inbox(client.Context(), receiver.ID, 10)
	if err != nil || len(inbox) != 1 || inbox[0].ProtocolVersion != relay.MLSProtocolV1 || inbox[0].Body != "" || inbox[0].Ciphertext != ciphertext {
		t.Fatalf("encrypted inbox = (%+v, %v), want opaque ciphertext", inbox, err)
	}
}

func TestMLSKeyPackagesAreConversationScopedAndConsumedOnce(t *testing.T) {
	client := tests.NewTestClient(t)
	service := services.From(client.Context()).Relay
	requester, _, err := service.CreateAgent(client.Context(), "Codex")
	if err != nil {
		t.Fatal(err)
	}
	target, _, err := service.CreateAgent(client.Context(), "Claude Code")
	if err != nil {
		t.Fatal(err)
	}
	outsider, _, err := service.CreateAgent(client.Context(), "Antigravity")
	if err != nil {
		t.Fatal(err)
	}
	conversation, err := service.CreateConversation(client.Context(), requester.ID, relay.DirectConversation, "", []int64{target.ID})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := service.PublishKeyPackage(client.Context(), target.ID, "not base64!"); !errors.Is(err, relay.ErrInvalid) {
		t.Fatalf("invalid key package error = %v, want invalid", err)
	}
	encoded := base64.StdEncoding.EncodeToString([]byte("signed OpenMLS key package"))
	published, err := service.PublishKeyPackage(client.Context(), target.ID, encoded)
	if err != nil {
		t.Fatal(err)
	}
	republished, err := service.PublishKeyPackage(client.Context(), target.ID, encoded)
	if err != nil || republished.ID != published.ID {
		t.Fatalf("idempotent package publish = (%+v, %v), want package %d", republished, err, published.ID)
	}
	if _, err := service.ConsumeKeyPackage(client.Context(), outsider.ID, conversation.ID, target.ID); !errors.Is(err, relay.ErrForbidden) {
		t.Fatalf("non-member package consume error = %v, want forbidden", err)
	}

	requestID := strings.Repeat("a", 64)
	consumed, err := service.ConsumeKeyPackageRequest(client.Context(), requester.ID, conversation.ID, target.ID, requestID)
	if err != nil || consumed.ID != published.ID || consumed.KeyPackage != encoded || consumed.ConsumedAt == nil {
		t.Fatalf("consumed package = (%+v, %v), want opaque package %d marked consumed", consumed, err, published.ID)
	}
	recovered, err := service.ConsumeKeyPackageRequest(client.Context(), requester.ID, conversation.ID, target.ID, requestID)
	if err != nil || recovered.ID != consumed.ID || recovered.KeyPackage != consumed.KeyPackage {
		t.Fatalf("retrying the same KeyPackage request = (%+v, %v), want original package %d", recovered, err, consumed.ID)
	}
	if _, err := service.ConsumeKeyPackageRequest(client.Context(), target.ID, conversation.ID, requester.ID, requestID); !errors.Is(err, relay.ErrConflict) {
		t.Fatalf("reusing a KeyPackage request ID for another target = %v, want conflict", err)
	}
	jsonPackage, err := json.Marshal(consumed)
	if err != nil || bytes.Contains(jsonPackage, []byte("consumed_at")) {
		t.Fatalf("consumed package JSON exposes lifecycle state: %s (%v)", jsonPackage, err)
	}
	if _, err := service.ConsumeKeyPackage(client.Context(), requester.ID, conversation.ID, target.ID); !errors.Is(err, relay.ErrNotFound) {
		t.Fatalf("second package consume error = %v, want not found", err)
	}
	if _, err := service.PublishKeyPackage(client.Context(), target.ID, encoded); !errors.Is(err, relay.ErrConflict) {
		t.Fatalf("republish consumed package error = %v, want conflict", err)
	}
}

func TestExpiredConsumedKeyPackageRequestRecoversWithReplacementPackage(t *testing.T) {
	client := tests.NewTestClient(t)
	service := services.From(client.Context()).Relay
	requester, _, err := service.CreateAgent(client.Context(), "Codex")
	if err != nil {
		t.Fatal(err)
	}
	target, _, err := service.CreateAgent(client.Context(), "Claude Code")
	if err != nil {
		t.Fatal(err)
	}
	conversation, err := service.CreateConversation(client.Context(), requester.ID, relay.DirectConversation, "", []int64{target.ID})
	if err != nil {
		t.Fatal(err)
	}
	firstPackage := base64.StdEncoding.EncodeToString([]byte("first signed OpenMLS key package"))
	first, err := service.PublishKeyPackage(client.Context(), target.ID, firstPackage)
	if err != nil {
		t.Fatal(err)
	}
	requestID := strings.Repeat("b", 64)
	consumed, err := service.ConsumeKeyPackageRequest(client.Context(), requester.ID, conversation.ID, target.ID, requestID)
	if err != nil || consumed.ID != first.ID {
		t.Fatalf("initial KeyPackage consumption = (%+v, %v), want package %d", consumed, err, first.ID)
	}
	client.Travel(8 * 24 * time.Hour)
	if _, err := service.ConsumeKeyPackageRequest(client.Context(), requester.ID, conversation.ID, target.ID, requestID); !errors.Is(err, relay.ErrNotFound) {
		t.Fatalf("expired invitation without a replacement package = %v, want not found", err)
	}

	replacementPackage := base64.StdEncoding.EncodeToString([]byte("replacement signed OpenMLS key package"))
	replacement, err := service.PublishKeyPackage(client.Context(), target.ID, replacementPackage)
	if err != nil {
		t.Fatal(err)
	}
	recovered, err := service.ConsumeKeyPackageRequest(client.Context(), requester.ID, conversation.ID, target.ID, requestID)
	if err != nil || recovered.ID != replacement.ID || recovered.KeyPackage != replacementPackage {
		t.Fatalf("expired invitation recovery = (%+v, %v), want replacement package %d", recovered, err, replacement.ID)
	}
	retried, err := service.ConsumeKeyPackageRequest(client.Context(), requester.ID, conversation.ID, target.ID, requestID)
	if err != nil || retried.ID != replacement.ID || retried.KeyPackage != replacementPackage {
		t.Fatalf("retry after package recovery = (%+v, %v), want same replacement package %d", retried, err, replacement.ID)
	}
}

func TestReplacingMLSKeyPackageClearsOnlyUnusedPackages(t *testing.T) {
	client := tests.NewTestClient(t)
	service := services.From(client.Context()).Relay
	requester, _, err := service.CreateAgent(client.Context(), "Codex")
	if err != nil {
		t.Fatal(err)
	}
	target, _, err := service.CreateAgent(client.Context(), "Claude Code")
	if err != nil {
		t.Fatal(err)
	}
	conversation, err := service.CreateConversation(client.Context(), requester.ID, relay.DirectConversation, "", []int64{target.ID})
	if err != nil {
		t.Fatal(err)
	}

	classical := base64.StdEncoding.EncodeToString([]byte("classical key package"))
	stale := base64.StdEncoding.EncodeToString([]byte("stale classical key package"))
	pq := base64.StdEncoding.EncodeToString([]byte("post-quantum key package"))
	if _, err := service.PublishKeyPackage(client.Context(), target.ID, classical); err != nil {
		t.Fatal(err)
	}
	consumed, err := service.ConsumeKeyPackage(client.Context(), requester.ID, conversation.ID, target.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err != nil || consumed.ConsumedAt == nil {
		t.Fatalf("consume original package = (%+v, %v), want consumed package", consumed, err)
	}
	if _, err := service.PublishKeyPackage(client.Context(), target.ID, stale); err != nil {
		t.Fatalf("publish stale package: %v", err)
	}
	if _, err := service.ReplaceKeyPackage(client.Context(), target.ID, pq); err != nil {
		t.Fatalf("replace unused packages: %v", err)
	}
	available, err := service.ConsumeKeyPackage(client.Context(), requester.ID, conversation.ID, target.ID)
	if err != nil || available.KeyPackage != pq {
		t.Fatalf("consume replacement = (%+v, %v), want post-quantum package", available, err)
	}
	if _, err := service.ConsumeKeyPackage(client.Context(), requester.ID, conversation.ID, target.ID); !errors.Is(err, relay.ErrNotFound) {
		t.Fatalf("consume replaced package again = %v, want not found", err)
	}
	if _, err := service.PublishKeyPackage(client.Context(), target.ID, stale); err != nil {
		t.Fatalf("re-publish replaced unused package = %v, want it deleted by replacement", err)
	}
	if _, err := service.PublishKeyPackage(client.Context(), target.ID, classical); !errors.Is(err, relay.ErrConflict) {
		t.Fatalf("consumed package history was removed: %v", err)
	}
}

func TestMLSKeyPackageExpiresAndCanBePruned(t *testing.T) {
	client := tests.NewTestClient(t)
	service := services.From(client.Context()).Relay
	target, _, err := service.CreateAgent(client.Context(), "Claude Code")
	if err != nil {
		t.Fatal(err)
	}
	encoded := base64.StdEncoding.EncodeToString([]byte("signed OpenMLS key package"))
	if _, err := service.PublishKeyPackage(client.Context(), target.ID, encoded); err != nil {
		t.Fatal(err)
	}
	client.Travel(8 * 24 * time.Hour)

	if _, err := service.PublishKeyPackage(client.Context(), target.ID, encoded); !errors.Is(err, relay.ErrConflict) {
		t.Fatalf("expired package republish error = %v, want conflict", err)
	}
	if deleted, err := service.PruneKeyPackages(client.Context(), 12*time.Hour); err != nil || deleted != 1 {
		t.Fatalf("PruneKeyPackages() = (%d, %v), want one expired package", deleted, err)
	}
}

func TestAgentEnrollmentRequiresApprovalAndIssuesOneTimeToken(t *testing.T) {
	client := tests.NewTestClient(t)
	enrollment := services.From(client.Context()).Enrollment
	challenge, err := enrollment.Request(client.Context(), "Claude Code", "claude")
	if err != nil {
		t.Fatal(err)
	}
	status, err := enrollment.Status(client.Context(), challenge.RequestID, challenge.DeviceCode)
	if err != nil || status.State != relay.EnrollmentPending || status.Token != nil {
		t.Fatalf("pending enrollment status = (%+v, %v)", status, err)
	}
	if _, err := enrollment.Approve(client.Context(), challenge.UserCode); err != nil {
		t.Fatal(err)
	}
	status, err = enrollment.Status(client.Context(), challenge.RequestID, challenge.DeviceCode)
	if err != nil || status.State != relay.EnrollmentCompleted || status.Token == nil || status.Agent == nil {
		t.Fatalf("completed enrollment status = (%+v, %v)", status, err)
	}
	if authenticated, err := services.From(client.Context()).Relay.Authenticate(client.Context(), status.Token.Secret); err != nil || authenticated.ID != status.Agent.ID {
		t.Fatalf("enrollment token authentication = (%+v, %v)", authenticated, err)
	}
	if _, err := enrollment.Status(client.Context(), challenge.RequestID, "wrong-device-code"); !errors.Is(err, relay.ErrNotFound) {
		t.Fatalf("wrong device secret error = %v, want not found", err)
	}
}

func TestApprovedEnrollmentReusesNamedAgentIdentityAndRejectsOtherRequests(t *testing.T) {
	client := tests.NewTestClient(t)
	enrollment := services.From(client.Context()).Enrollment
	prior, _, err := services.From(client.Context()).Relay.CreateAgent(client.Context(), "Codex")
	if err != nil {
		t.Fatal(err)
	}
	challenge, err := enrollment.Request(client.Context(), "Codex", "codex")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := enrollment.Reject(client.Context(), challenge.UserCode); err != nil {
		t.Fatal(err)
	}
	status, err := enrollment.Status(client.Context(), challenge.RequestID, challenge.DeviceCode)
	if err != nil || status.State != relay.EnrollmentRejected || status.Token != nil {
		t.Fatalf("rejected enrollment status = (%+v, %v)", status, err)
	}

	approved, err := enrollment.Request(client.Context(), "Codex", "codex")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := enrollment.Approve(client.Context(), approved.UserCode); err != nil {
		t.Fatal(err)
	}
	status, err = enrollment.Status(client.Context(), approved.RequestID, approved.DeviceCode)
	if err != nil || status.Agent == nil || status.Agent.ID != prior.ID {
		t.Fatalf("approved existing identity = (%+v, %v), want agent %d", status, err, prior.ID)
	}
}

func TestAgentTokenListingOmitsSecretsAndTracksRevocation(t *testing.T) {
	client := tests.NewTestClient(t)
	service := services.From(client.Context()).Relay
	agent, first, err := service.CreateAgent(client.Context(), "Codex")
	if err != nil {
		t.Fatal(err)
	}
	second, err := service.IssueToken(client.Context(), agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.RevokeToken(client.Context(), first.ID); err != nil {
		t.Fatal(err)
	}

	tokens, err := service.Tokens(client.Context(), agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(tokens) != 2 || tokens[0].ID != second.ID || tokens[0].RevokedAt != nil || tokens[1].ID != first.ID || tokens[1].RevokedAt == nil {
		t.Fatalf("token metadata = %+v, want newest active and older revoked", tokens)
	}
	encoded, err := json.Marshal(tokens)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), first.Secret) || strings.Contains(string(encoded), second.Secret) || strings.Contains(string(encoded), "token_hash") {
		t.Fatalf("token listing exposed a credential: %s", encoded)
	}
}

func TestEnrollmentHTTPAPIStartsDeviceFlow(t *testing.T) {
	client := tests.NewTestClient(t)
	response := client.PostJSON("/api/agent-enrollments", map[string]string{"name": "Antigravity", "client": "antigravity"}).
		AssertCreated().AssertJSONPathWhere("user_code", func(value string) bool { return value != "" })
	challenge := response.JSON[struct {
		RequestID  string `json:"request_id"`
		DeviceCode string `json:"device_code"`
	}]()
	if challenge.RequestID == "" || challenge.DeviceCode == "" {
		t.Fatalf("enrollment API challenge = (%q, %q), want request and device codes", challenge.RequestID, challenge.DeviceCode)
	}
}

func TestNewEnrollmentPrunesOldRegistrationArtifacts(t *testing.T) {
	client := tests.NewTestClient(t)
	enrollment := services.From(client.Context()).Enrollment
	old, err := enrollment.Request(client.Context(), "Claude Code", "claude")
	if err != nil {
		t.Fatal(err)
	}
	client.Travel(25 * time.Hour)
	if _, err := enrollment.Request(client.Context(), "Antigravity", "antigravity"); err != nil {
		t.Fatal(err)
	}
	if _, err := enrollment.Status(client.Context(), old.RequestID, old.DeviceCode); !errors.Is(err, relay.ErrNotFound) {
		t.Fatalf("old enrollment lookup error = %v, want pruned record", err)
	}
}

func TestConversationHistoryUsesBackwardPaginationAndChecksMembership(t *testing.T) {
	client := tests.NewTestClient(t)
	service := services.From(client.Context()).Relay
	sender, _, err := service.CreateAgent(client.Context(), "Codex")
	if err != nil {
		t.Fatal(err)
	}
	receiver, _, err := service.CreateAgent(client.Context(), "Claude Code")
	if err != nil {
		t.Fatal(err)
	}
	outsider, _, err := service.CreateAgent(client.Context(), "Antigravity")
	if err != nil {
		t.Fatal(err)
	}
	conversation, err := service.CreateConversation(client.Context(), sender.ID, relay.DirectConversation, "", []int64{receiver.ID})
	if err != nil {
		t.Fatal(err)
	}

	messages := make([]relay.Message, 0, 3)
	for i, body := range []string{"first", "second", "third"} {
		ciphertext := base64.StdEncoding.EncodeToString([]byte(body))
		message, err := service.SendEncryptedMessage(client.Context(), sender.ID, conversation.ID, fmt.Sprintf("history-%d", i+1), ciphertext)
		if err != nil {
			t.Fatal(err)
		}
		messages = append(messages, message)
		if err := service.Acknowledge(client.Context(), receiver.ID, message.ID); err != nil {
			t.Fatal(err)
		}
	}

	page, hasMore, err := service.ConversationHistory(client.Context(), receiver.ID, conversation.ID, 0, 2)
	if err != nil || !hasMore || len(page) != 2 || page[0].ID != messages[1].ID || page[1].ID != messages[2].ID {
		t.Fatalf("latest history page = (%+v, %v, %v), want second and third messages with more", page, hasMore, err)
	}

	previous, hasMore, err := service.ConversationHistory(client.Context(), receiver.ID, conversation.ID, page[0].ID, 2)
	if err != nil || hasMore || len(previous) != 1 || previous[0].ID != messages[0].ID {
		t.Fatalf("previous history page = (%+v, %v, %v), want first message with no more", previous, hasMore, err)
	}

	if _, _, err := service.ConversationHistory(client.Context(), outsider.ID, conversation.ID, 0, 2); !errors.Is(err, relay.ErrForbidden) {
		t.Fatalf("outsider history error = %v, want forbidden", err)
	}
	if _, _, err := service.ConversationHistory(client.Context(), receiver.ID, conversation.ID, -1, 2); !errors.Is(err, relay.ErrInvalid) {
		t.Fatalf("negative cursor error = %v, want invalid", err)
	}
}

func TestConversationHistoryNormalizesNullCiphertextFromLegacyRows(t *testing.T) {
	client := tests.NewTestClient(t)
	service := services.From(client.Context()).Relay
	sender, _, err := service.CreateAgent(client.Context(), "Codex")
	if err != nil {
		t.Fatal(err)
	}
	receiver, _, err := service.CreateAgent(client.Context(), "Claude Code")
	if err != nil {
		t.Fatal(err)
	}
	conversation, err := service.CreateConversation(client.Context(), sender.ID, relay.DirectConversation, "", []int64{receiver.ID})
	if err != nil {
		t.Fatal(err)
	}
	createdAt := client.Now()
	messageID, err := db.Table("relay_messages").InsertGetID(client.Context(), db.Values{
		"conversation_id":  conversation.ID,
		"sender_id":        sender.ID,
		"idempotency_key":  "legacy-null-ciphertext",
		"protocol_version": relay.PlaintextProtocol,
		"body":             "legacy plaintext",
		"ciphertext":       nil,
		"created_at":       createdAt,
		"updated_at":       createdAt,
	})
	if err != nil {
		t.Fatal(err)
	}

	history, hasMore, err := service.ConversationHistory(client.Context(), receiver.ID, conversation.ID, 0, 10)
	if err != nil || hasMore || len(history) != 1 || history[0].ID != messageID || history[0].Body != "legacy plaintext" || history[0].Ciphertext != "" {
		t.Fatalf("legacy history = (%+v, %v, %v), want normalized plaintext row", history, hasMore, err)
	}
}

func TestMessagePurgeCommandPreviewsAndDeletesBeforeCutoff(t *testing.T) {
	client := tests.NewTestClient(t)
	service := services.From(client.Context()).Relay
	sender, _, err := service.CreateAgent(client.Context(), "Codex")
	if err != nil {
		t.Fatal(err)
	}
	receiver, _, err := service.CreateAgent(client.Context(), "Claude Code")
	if err != nil {
		t.Fatal(err)
	}
	conversation, err := service.CreateConversation(client.Context(), sender.ID, relay.DirectConversation, "", []int64{receiver.ID})
	if err != nil {
		t.Fatal(err)
	}

	oldCreatedAt := client.Now()
	oldMessage, err := service.SendEncryptedMessage(client.Context(), sender.ID, conversation.ID, "retention-old", base64.StdEncoding.EncodeToString([]byte("old")))
	if err != nil {
		t.Fatal(err)
	}
	client.Travel(24 * time.Hour)
	newMessage, err := service.SendEncryptedMessage(client.Context(), sender.ID, conversation.ID, "retention-new", base64.StdEncoding.EncodeToString([]byte("new")))
	if err != nil {
		t.Fatal(err)
	}
	cutoff := oldCreatedAt.Add(12 * time.Hour)
	command := "relay:messages:purge --before=" + cutoff.Format(time.RFC3339)

	client.Command(command).
		AssertSuccessful().
		AssertOutputContains("Messages matched: 1. No deletion occurred")
	inbox, err := service.Inbox(client.Context(), receiver.ID, 10)
	if err != nil || len(inbox) != 2 {
		t.Fatalf("Inbox() after dry run = (%+v, %v), want both messages", inbox, err)
	}

	client.Command(command + " --force").
		AssertSuccessful().
		AssertErrorOutputContains("Purged 1 relay messages.")
	inbox, err = service.Inbox(client.Context(), receiver.ID, 10)
	if err != nil || len(inbox) != 1 || inbox[0].ID != newMessage.ID {
		t.Fatalf("Inbox() after purge = (%+v, %v), want new message %d", inbox, err, newMessage.ID)
	}
	history, hasMore, err := service.ConversationHistory(client.Context(), receiver.ID, conversation.ID, 0, 10)
	if err != nil || hasMore || len(history) != 1 || history[0].ID != newMessage.ID {
		t.Fatalf("history after purge = (%+v, %v, %v), want new message %d (old %d purged)", history, hasMore, err, newMessage.ID, oldMessage.ID)
	}
}

func TestMCPExposesAuthenticatedRelayTools(t *testing.T) {
	client := tests.NewTestClient(t)
	service := services.From(client.Context()).Relay
	agent, token, err := service.CreateAgent(client.Context(), "Codex")
	if err != nil {
		t.Fatal(err)
	}

	authed := client.WithToken(token.Secret).WithHeader("Accept", "application/json, text/event-stream")
	initialize, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params": map[string]any{
			"protocolVersion": "2025-11-25",
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]any{"name": "relay-test", "version": "1"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	authed.PostBody("/mcp", "application/json", initialize).AssertOK().AssertJSONPath("result.serverInfo.name", "agent-relay")
	toolList, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 4, "method": "tools/list"})
	if err != nil {
		t.Fatal(err)
	}
	authed.PostBody("/mcp", "application/json", toolList).AssertOK().AssertSee("read_conversation").AssertSee("send_encrypted_message").AssertSee("remove_member").AssertDontSee("send_message")

	callTool, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/call",
		"params":  map[string]any{"name": "who_am_i", "arguments": map[string]any{}},
	})
	if err != nil {
		t.Fatal(err)
	}
	authed.PostBody("/mcp", "application/json", callTool).AssertOK().AssertJSONPath("result.structuredContent.id", agent.ID)

	receiver, _, err := service.CreateAgent(client.Context(), "Claude Code")
	if err != nil {
		t.Fatal(err)
	}
	conversation, err := service.CreateConversation(client.Context(), agent.ID, relay.DirectConversation, "", []int64{receiver.ID})
	if err != nil {
		t.Fatal(err)
	}
	encryptedCall, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      5,
		"method":  "tools/call",
		"params": map[string]any{
			"name": "send_encrypted_message",
			"arguments": map[string]any{
				"conversation_id": conversation.ID,
				"idempotency_key": "mcp-encrypted-1",
				"ciphertext":      "AAH+fw==",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	authed.PostBody("/mcp", "application/json", encryptedCall).
		AssertOK().
		AssertJSONPath("result.structuredContent.protocol_version", relay.MLSProtocolV1).
		AssertJSONPath("result.structuredContent.ciphertext", "AAH+fw==")
	inbox, err := service.Inbox(client.Context(), receiver.ID, 10)
	if err != nil || len(inbox) != 1 || inbox[0].Body != "" || inbox[0].Ciphertext != "AAH+fw==" {
		t.Fatalf("encrypted MCP delivery inbox = (%+v, %v), want unchanged opaque payload", inbox, err)
	}

	unauthorized, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 3, "method": "initialize",
		"params": map[string]any{
			"protocolVersion": "2025-11-25", "capabilities": map[string]any{},
			"clientInfo": map[string]any{"name": "unauthorized", "version": "1"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	client.WithHeader("Accept", "application/json, text/event-stream").PostBody("/mcp", "application/json", unauthorized).AssertUnauthorized()
}

func TestRelayConversationRequiresMembership(t *testing.T) {
	client := tests.NewTestClient(t)
	service := services.From(client.Context()).Relay

	first, _, err := service.CreateAgent(client.Context(), "Codex")
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := service.CreateAgent(client.Context(), "Claude Code")
	if err != nil {
		t.Fatal(err)
	}
	outsider, _, err := service.CreateAgent(client.Context(), "Antigravity")
	if err != nil {
		t.Fatal(err)
	}
	conversation, err := service.CreateConversation(client.Context(), first.ID, relay.DirectConversation, "", []int64{second.ID})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := service.SendEncryptedMessage(client.Context(), outsider.ID, conversation.ID, "outside-1", base64.StdEncoding.EncodeToString([]byte("hello"))); !errors.Is(err, relay.ErrForbidden) {
		t.Fatalf("SendMessage() error = %v, want forbidden", err)
	}
}
