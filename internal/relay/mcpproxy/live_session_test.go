// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay"
	"app/internal/relay/livesession"
	"app/internal/relay/replydelivery"
)

// TestLiveDecisionStateSurvivesRestart stores an offered message, which has
// no retry deadline yet, and refuses an unknown live reason.
func TestLiveDecisionStateSurvivesRestart(t *testing.T) {
	state := newJSONDeliveryState(filepath.Join(t.TempDir(), "watcher.json"))
	record := replydelivery.DeliveryRecord{LiveClaimDeadline: time.Date(2026, 12, 7, 19, 3, 0, 0, time.UTC)}
	if err := state.SaveSchedule(replydelivery.DeliverySchedule{41: record}); err != nil {
		t.Fatal(err)
	}
	assertLoadedRecord(t, state, record)
	if _, err := decodeDeliverySchedule([]byte(`{"5":{"live_fallback":"live_maybe"}}`)); err == nil {
		t.Fatal("unknown live fallback reason accepted")
	}
}

// TestLivePortsOnlyWithOptIn keeps the default watcher unchanged: no live
// ports and no cached message text unless the bridge flag is set.
func TestLivePortsOnlyWithOptIn(t *testing.T) {
	files := newAutonomousWatcherFiles(t.TempDir(), "install-1")
	bridge := autonomousBridge{client: relay.ClientClaude, membership: scriptedMembership{direct: true}}
	if ports := withLiveDeliveryPorts(replydelivery.ReplyDeliveryPorts{}, bridge, files, nil); ports.Live != nil || ports.Membership != nil || liveMessageBodies(bridge) != nil {
		t.Fatal("live delivery wired without --live-session-delivery")
	}
	bridge.liveSessionDelivery = true
	ports := withLiveDeliveryPorts(replydelivery.ReplyDeliveryPorts{}, bridge, files, liveMessageBodies(bridge))
	if ports.Live == nil || ports.Membership == nil {
		t.Fatal("live delivery not wired with the flag")
	}
}

// TestBridgeTransportIsPlainStdioUnlessClaudeOptsIn checks that only a
// Claude bridge with the flag declares the channel and wraps stdio.
func TestBridgeTransportIsPlainStdioUnlessClaudeOptsIn(t *testing.T) {
	for _, test := range []struct {
		client      relay.AgentClient
		live, wants bool
	}{{relay.ClientClaude, false, false}, {relay.ClientCodex, true, false}, {relay.ClientClaude, true, true}} {
		stdio := newBridgeTransport(test.client, SecureBridgeOptions{LiveSessionDelivery: test.live})
		declared := declaresChannel(stdio.serverOptions(mcp.ServerOptions{}))
		if (stdio.channel != nil) != test.wants || declared != test.wants {
			t.Errorf("%s live=%v: channel %v, capability %v", test.client, test.live, stdio.channel != nil, declared)
		}
	}
}

// declaresChannel reports whether options declare the Claude channel.
func declaresChannel(options mcp.ServerOptions) bool {
	if options.Capabilities == nil {
		return false
	}
	_, declared := options.Capabilities.Experimental[livesession.ClaudeChannelCapability]
	return declared
}

// TestLiveDeliveryRefusedInReplyTurnChild keeps background turns from ever
// receiving pushes meant for the user's session.
func TestLiveDeliveryRefusedInReplyTurnChild(t *testing.T) {
	t.Setenv(autonomousChildEnvironment, "1")
	if err := (SecureBridgeOptions{LiveSessionDelivery: true}).validate(); err == nil {
		t.Fatal("reply-turn child accepted --live-session-delivery")
	}
}

// TestMessageBodiesKeepOnlyTheLatestDecryptedListing drops text of
// messages that left the inbox and never keeps lifecycle items.
func TestMessageBodiesKeepOnlyTheLatestDecryptedListing(t *testing.T) {
	bodies := newMessageBodies()
	bodies.remember([]autonomousMessage{{ID: 1, Protocol: decryptedMLSProtocol, Body: "first"}, {ID: 2, Protocol: "mls-v1", Body: "x"}})
	bodies.remember([]autonomousMessage{{ID: 3, Protocol: decryptedMLSProtocol, Body: "third"}})
	if _, kept := bodies.body(1); kept {
		t.Fatal("text of a message no longer listed was kept")
	}
	if body, found := bodies.body(3); !found || body != "third" {
		t.Fatalf("body = %q, %v", body, found)
	}
	(*messageBodies)(nil).remember([]autonomousMessage{{ID: 4}})
}

// TestLiveSessionFileRejectsTamperedRecords refuses a record for another
// provider and a Codex target with a relative socket path.
func TestLiveSessionFileRejectsTamperedRecords(t *testing.T) {
	path := filepath.Join(t.TempDir(), "live.json")
	store := LiveSessionFile{path: path, provider: relay.ClientCodex}
	for _, content := range []string{
		`{"provider":"claude","claude_session_id":"3f1c2a4e-1111-4222-8333-944455556666","peers":[12],"channels":["claude-channel"]}`,
		`{"provider":"codex","codex_thread_id":"t1","codex_socket":"relative.sock","peers":[12],"channels":["codex-app-server"]}`,
	} {
		if os.WriteFile(path, []byte(content), 0600) != nil {
			t.Fatal("write registration")
		}
		if _, err := store.CurrentLiveSession(); err == nil {
			t.Errorf("record %s accepted", content)
		}
	}
}
