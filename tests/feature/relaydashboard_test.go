package feature_test

import (
	"testing"

	"app/internal/relay"
	"app/services"
	"app/tests"
)

func TestRelayDashboardShowsMetadataWithoutMessageContents(t *testing.T) {
	client := tests.New(t)
	service := services.From(client.Context()).Relay
	sender, _, err := service.CreateAgent(client.Context(), "Codex")
	if err != nil {
		t.Fatal(err)
	}
	receiver, _, err := service.CreateAgent(client.Context(), "Antigravity")
	if err != nil {
		t.Fatal(err)
	}
	conversation, err := service.CreateConversation(client.Context(), sender.ID, relay.DirectConversation, "Dashboard test", []int64{receiver.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.SendMessage(client.Context(), sender.ID, conversation.ID, "dashboard-test-1", "private-body-must-not-render"); err != nil {
		t.Fatal(err)
	}

	client.WithIP("127.0.0.1").Get("/relay").AssertOK().AssertInertia("Relay/Index").AssertSee("Codex").AssertSee("Antigravity").AssertSee("plaintext").AssertDontSee("private-body-must-not-render")
}

func TestRelayDashboardRejectsNonLoopbackClients(t *testing.T) {
	client := tests.New(t)
	client.WithIP("203.0.113.7").Get("/relay").AssertNotFound()
}
