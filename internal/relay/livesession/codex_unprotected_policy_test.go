// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"errors"
	"strings"
	"testing"

	"app/internal/relay/replydelivery"
)

// allowPeers is an [UnprotectedPushPolicy] for a fixed set of senders.
type allowPeers replydelivery.PeerAllowlist

// AllowsUnprotectedPush reports whether sender is listed.
func (peers allowPeers) AllowsUnprotectedPush(sender replydelivery.PeerID) bool {
	return replydelivery.PeerAllowlist(peers).Contains(sender)
}

// offerUnprotected offers the sample message from agent 12 to a thread that
// runs without approvals, under policy.
func offerUnprotected(t *testing.T, policy UnprotectedPushPolicy) (*fakeAppServer, replydelivery.LiveOffer, error) {
	t.Helper()
	server := startFakeAppServer(t)
	server.results["thread/resume"] = unattendedThreads["policy never"]
	target := CodexTarget{Thread: "thread-1", SocketPath: server.socketPath}
	notifier := NewCodexAppServerNotifierWithPolicy(WebSocketAppServerDialer{}, target, LinkedOwnerOnlySocket{}, windows(1), policy)
	offer, err := notifier.Offer(t.Context(), sampleLiveMessage)
	return server, offer, err
}

// TestCodexUnprotectedPushForListedSender checks a listed sender's push is
// written with the fixed unprotected note last and reported as unprotected.
func TestCodexUnprotectedPushForListedSender(t *testing.T) {
	server, offer, err := offerUnprotected(t, allowPeers{12})
	if err != nil || offer != replydelivery.LiveOfferedUnprotected {
		t.Fatalf("offer %v, err %v", offer, err)
	}
	if text := turnStartText(t, server); !strings.HasSuffix(text, unprotectedPushNote) {
		t.Fatalf("push text does not end with the note: %q", text)
	}
}

// TestCodexUnprotectedPushRefusedForOtherSenders checks the allow-list and
// the strict default.
func TestCodexUnprotectedPushRefusedForOtherSenders(t *testing.T) {
	for _, policy := range []UnprotectedPushPolicy{allowPeers{15}, StrictAttendance{}} {
		server, _, err := offerUnprotected(t, policy)
		if !errors.Is(err, replydelivery.ErrLiveSessionUnprotected) || server.sawMethod("turn/start") {
			t.Fatalf("%T: err %v", policy, err)
		}
	}
}

// TestCodexUnprotectedPushStillNeedsOneWindow checks the allow-list never
// bypasses the attended-window check.
func TestCodexUnprotectedPushStillNeedsOneWindow(t *testing.T) {
	server := startFakeAppServer(t)
	server.results["thread/resume"] = unattendedThreads["policy never"]
	target := CodexTarget{Thread: "thread-1", SocketPath: server.socketPath}
	notifier := NewCodexAppServerNotifierWithPolicy(WebSocketAppServerDialer{}, target, LinkedOwnerOnlySocket{}, windows(0), allowPeers{12})
	if _, err := notifier.Offer(t.Context(), sampleLiveMessage); !errors.Is(err, replydelivery.ErrLiveSessionUnavailable) || server.sawMethod("turn/start") {
		t.Fatalf("no window: %v", err)
	}
}

// turnStartText returns the text input of the recorded turn/start.
func turnStartText(t *testing.T, server *fakeAppServer) string {
	t.Helper()
	for _, message := range server.messages() {
		if message["method"] != "turn/start" {
			continue
		}
		input := message["params"].(map[string]any)["input"].([]any)
		return input[0].(map[string]any)["text"].(string)
	}
	t.Fatal("no turn/start recorded")
	return ""
}
