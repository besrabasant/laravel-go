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

// TestLiveDecisionStateSurvivesRestart stores an offered message with the
// retry deadline the core always gives it, and refuses an unknown live
// reason and a record without next_attempt, as earlier versions do.
func TestLiveDecisionStateSurvivesRestart(t *testing.T) {
	state := newJSONDeliveryState(filepath.Join(t.TempDir(), "watcher.json"))
	offeredAt := time.Date(2026, 12, 7, 19, 0, 0, 0, time.UTC)
	record := replydelivery.DeliveryRecord{NextAttempt: offeredAt, LiveClaimDeadline: offeredAt.Add(3 * time.Minute)}
	if err := state.SaveSchedule(replydelivery.DeliverySchedule{41: record}); err != nil {
		t.Fatal(err)
	}
	assertLoadedRecord(t, state, record)
	for _, invalid := range []string{
		`{"5":{"next_attempt":"2026-12-07T19:00:00Z","live_fallback":"live_maybe"}}`,
		`{"5":{"next_attempt":"0001-01-01T00:00:00Z","live_fallback":"live_declined"}}`,
	} {
		if _, err := decodeDeliverySchedule([]byte(invalid)); err == nil {
			t.Fatalf("invalid record accepted: %s", invalid)
		}
	}
}

// TestLivePortsOnlyWithOptIn keeps the default watcher unchanged: no live
// ports and no cached message text unless the bridge flag is set.
func TestLivePortsOnlyWithOptIn(t *testing.T) {
	files := newAutonomousWatcherFiles(t.TempDir(), "install-1")
	bridge := autonomousBridge{client: relay.ClientClaude, membership: scriptedMembership{direct: true}}
	if ports := withLiveDeliveryPorts(replydelivery.ReplyDeliveryPorts{}, bridge, files, nil); ports.Live != nil || ports.Membership != nil || inboxListingFor(bridge).keepBodies {
		t.Fatal("live delivery wired without --live-session-delivery")
	}
	bridge.liveSessionDelivery = true
	ports := withLiveDeliveryPorts(replydelivery.ReplyDeliveryPorts{}, bridge, files, inboxListingFor(bridge))
	if ports.Live == nil || ports.Membership == nil || ports.Senders == nil {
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

// TestLivePeersNeedLiveDelivery refuses --live-session-peer without
// --live-session-delivery, so naming peers never registers on its own.
func TestLivePeersNeedLiveDelivery(t *testing.T) {
	if err := (SecureBridgeOptions{LivePeers: replydelivery.PeerAllowlist{12}}).validate(); err == nil {
		t.Fatal("peers accepted without --live-session-delivery")
	}
}

// TestInboxListingKeepsOnlyTheLatestDecryptedListing drops messages that
// left the inbox, never keeps lifecycle items, and keeps text only for live
// pushes.
func TestInboxListingKeepsOnlyTheLatestDecryptedListing(t *testing.T) {
	listing := newInboxListing(true)
	listing.remember([]autonomousMessage{{ID: 1, Protocol: decryptedMLSProtocol, Body: "first"}, {ID: 2, Protocol: "mls-v1", Body: "x"}})
	listing.remember([]autonomousMessage{{ID: 3, Protocol: decryptedMLSProtocol, Body: "third"}})
	if _, kept := listing.message(1); kept {
		t.Fatal("a message no longer listed was kept")
	}
	if entry, found := listing.message(3); !found || entry.body != "third" {
		t.Fatalf("entry = %+v, %v", entry, found)
	}
	forksOnly := newInboxListing(false)
	forksOnly.remember([]autonomousMessage{{ID: 5, Protocol: decryptedMLSProtocol, Body: "secret"}})
	if entry, _ := forksOnly.message(5); entry.body != "" {
		t.Fatal("message text kept without live-session delivery")
	}
	(*inboxListing)(nil).remember([]autonomousMessage{{ID: 4}})
}

// tamperedRecords are registration files a Codex bridge must refuse.
var tamperedRecords = []string{
	`{"provider":"claude","claude_session_id":"3f1c2a4e-1111-4222-8333-944455556666","peers":[12],"channels":["claude-channel"]}`,
	`{"provider":"codex","codex_thread_id":"t1","codex_socket":"relative.sock","peers":[12],"channels":["codex-app-server"]}`,
	`{"provider":"codex","codex_thread_id":"t1","codex_socket":"/run/c.sock","peers":[12],"channels":["codex-app-server"],"source":"self"}`,
	`{"provider":"codex","codex_thread_id":"t1","codex_socket":"/run/c.sock","peers":[12],"channels":["codex-app-server"],"source":"tool"}`,
	`{"provider":"codex","codex_thread_id":"t1","codex_socket":"/run/c.sock","peers":[12],"channels":["codex-app-server"],"active":false}`,
}

// TestLiveSessionFileRejectsTamperedRecords refuses a record for another
// provider, a Codex target with a relative socket path, a self-registration
// without its ID, an unknown source, and a withdrawn manual record.
func TestLiveSessionFileRejectsTamperedRecords(t *testing.T) {
	path := filepath.Join(t.TempDir(), "live.json")
	store := LiveSessionFile{path: path, provider: relay.ClientCodex}
	for _, content := range tamperedRecords {
		if os.WriteFile(path, []byte(content), 0600) != nil {
			t.Fatal("write registration")
		}
		if _, err := store.CurrentLiveSession(); err == nil {
			t.Errorf("record %s accepted", content)
		}
	}
}
