package feature_test

import (
	"encoding/json"
	"errors"
	"testing"

	"app/internal/relay"
	"app/services"
	"app/tests"
)

func TestAgentsExchangeMessagesWithAtLeastOnceAcknowledgements(t *testing.T) {
	client := tests.New(t)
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

	message, err := service.SendMessage(client.Context(), sender.ID, conversation.ID, "turn-42-message-1", "Please review the migration.")
	if err != nil {
		t.Fatal(err)
	}
	retried, err := service.SendMessage(client.Context(), sender.ID, conversation.ID, "turn-42-message-1", "Please review the migration.")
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

func TestMCPExposesAuthenticatedRelayTools(t *testing.T) {
	client := tests.New(t)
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
	client := tests.New(t)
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

	if _, err := service.SendMessage(client.Context(), outsider.ID, conversation.ID, "outside-1", "hello"); !errors.Is(err, relay.ErrForbidden) {
		t.Fatalf("SendMessage() error = %v, want forbidden", err)
	}
}
