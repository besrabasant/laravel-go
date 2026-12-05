// SPDX-License-Identifier: MIT
// Version: 1.0.0

package feature_test

import (
	"testing"

	"app/internal/relay"
	"app/services"
	"app/tests"
)

func TestRelayDashboardShowsMetadataWithoutMessageContents(t *testing.T) {
	client := tests.NewTestClient(t)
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
	if _, err := service.SendEncryptedMessage(client.Context(), sender.ID, conversation.ID, "dashboard-test-1", "cHJpdmF0ZS1ib2R5LW11c3Qtbm90LXJlbmRlcg=="); err != nil {
		t.Fatal(err)
	}

	client.WithIP("127.0.0.1").Get("/relay").AssertOK().AssertInertia("Relay/Index").AssertSee("Codex").AssertSee("Antigravity").AssertSee("mls-v1").AssertDontSee("private-body-must-not-render")
}

func TestRelayDashboardRejectsNonLoopbackClients(t *testing.T) {
	client := tests.NewTestClient(t)
	client.WithIP("203.0.113.7").Get("/relay").AssertNotFound()
}
