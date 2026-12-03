package feature_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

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

func TestConversationHistoryUsesBackwardPaginationAndChecksMembership(t *testing.T) {
	client := tests.New(t)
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
		message, err := service.SendMessage(client.Context(), sender.ID, conversation.ID, fmt.Sprintf("history-%d", i+1), body)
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

func TestMessagePurgeCommandPreviewsAndDeletesBeforeCutoff(t *testing.T) {
	client := tests.New(t)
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
	oldMessage, err := service.SendMessage(client.Context(), sender.ID, conversation.ID, "retention-old", "old")
	if err != nil {
		t.Fatal(err)
	}
	client.Travel(24 * time.Hour)
	newMessage, err := service.SendMessage(client.Context(), sender.ID, conversation.ID, "retention-new", "new")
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
	toolList, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 4, "method": "tools/list"})
	if err != nil {
		t.Fatal(err)
	}
	authed.PostBody("/mcp", "application/json", toolList).AssertOK().AssertSee("read_conversation")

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
